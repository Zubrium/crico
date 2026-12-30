package command

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/briandowns/spinner"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func language(args []string) string {
	for i, v := range args {
		if v == "--lang" && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(v, "--lang=") {
			return strings.TrimPrefix(v, "--lang=")
		}
	}
	for _, k := range []string{"CRICO_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if strings.HasPrefix(strings.ToLower(v), "ru") {
				return "ru"
			}
			return "en"
		}
	}
	return "en"
}

type response struct {
	Details *cli.ErrorDetails `json:"error_details,omitempty"`
	Version string            `json:"version"`
	Status  string            `json:"status"`
	Result  cli.Report        `json:"result"`
	Error   string            `json:"error,omitempty"`
}

func tty(w io.Writer) bool { f, ok := w.(*os.File); return ok && term.IsTerminal(int(f.Fd())) }
func readPlan(path string) (cli.Report, error) {
	var saved struct {
		Result cli.Report `json:"result"`
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return saved.Result, err
	}
	if json.Unmarshal(b, &saved) != nil || saved.Result.Project == "" {
		return saved.Result, fmt.Errorf("invalid plan file")
	}
	return saved.Result, nil
}
func Run(ctx context.Context, args []string, out, errOut io.Writer, version string) int {
	lang := language(args)
	tr := func(en, ru string) string {
		if lang == "ru" {
			return ru
		}
		return en
	}
	var dir, format string
	var parallelism int
	var serviceTimeouts, serviceURLs, serviceSockets, tokenEnvs, recipients, credentialAddresses map[string]string
	root := &cobra.Command{Use: "crico", Version: version, Short: tr("Crico configuration tools", "Управление конфигурацией Crico"), SilenceUsage: true, SilenceErrors: true}
	root.SetOut(out)
	root.SetErr(errOut)
	root.SetArgs(args)
	root.CompletionOptions.DisableDefaultCmd = true
	flags := root.PersistentFlags()
	flags.StringVar(&dir, "dir", ".", tr("project directory", "каталог проекта"))
	flags.StringVar(&format, "output", "text", "text | json")
	flags.StringVar(&lang, "lang", lang, "ru | en")
	flags.IntVar(&parallelism, "parallelism", 4, tr("maximum concurrent operations", "максимум одновременных операций"))
	flags.StringToStringVar(&serviceTimeouts, "service-timeout", nil, tr("service=duration", "сервис=длительность"))
	flags.StringToStringVar(&serviceURLs, "service-url", nil, tr("service=HTTPS URL", "сервис=адрес HTTPS"))
	flags.StringToStringVar(&serviceSockets, "service-socket", nil, tr("service=Unix socket", "сервис=Unix-сокет"))
	flags.StringToStringVar(&tokenEnvs, "service-token-env", nil, tr("service=environment variable", "сервис=имя переменной окружения"))
	flags.StringToStringVar(&recipients, "service-recipient", nil, tr("service=recipient ID", "сервис=идентификатор получателя"))
	flags.StringToStringVar(&credentialAddresses, "service-credential-address", nil, tr("service=credential-bound address", "сервис=адрес для учётных данных"))
	var report cli.Report
	executed := false
	var stopProgress func()
	confirm := func(plan cli.Report) bool {
		if format != "text" || !tty(out) || !tty(errOut) || !tty(os.Stdin) {
			return false
		}
		if stopProgress != nil {
			stopProgress()
			stopProgress = nil
		}
		return prompt(os.Stdin, errOut, lang, plan)
	}
	type action func(cli.Engine) (cli.Report, error)
	add := func(parent *cobra.Command, name, help string, call action) *cobra.Command {
		cmd := &cobra.Command{Use: name, Short: help, Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
			executed = true
			if lang != "ru" && lang != "en" || format != "text" && format != "json" {
				return fmt.Errorf("invalid --lang or --output")
			}
			if format == "text" && tty(out) && tty(errOut) && os.Getenv("NO_COLOR") == "" {
				sp := spinner.New(spinner.CharSets[14], 100*time.Millisecond, spinner.WithWriter(errOut))
				sp.Start()
				stopProgress = sp.Stop
				defer func() {
					if stopProgress != nil {
						stopProgress()
					}
				}()
			}
			if parallelism <= 0 {
				return fmt.Errorf("parallelism must be positive")
			}
			connections := map[string]cli.Connection{}
			for name, timeout := range serviceTimeouts {
				connections[name] = cli.Connection{Timeout: timeout}
			}
			for name, url := range serviceURLs {
				c := connections[name]
				c.URL = url
				connections[name] = c
			}
			for name, socket := range serviceSockets {
				c := connections[name]
				if c.URL != "" {
					return fmt.Errorf("conflicting transport for %s", name)
				}
				c.Socket = socket
				connections[name] = c
			}
			for name, value := range tokenEnvs {
				c := connections[name]
				c.TokenEnv = value
				connections[name] = c
			}
			for name, value := range recipients {
				c := connections[name]
				c.RecipientServiceID = value
				connections[name] = c
			}
			for name, value := range credentialAddresses {
				c := connections[name]
				c.CredentialAddress = value
				connections[name] = c
			}
			var err error
			report, err = call(cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir, Connections: connections, MaxParallelism: parallelism})
			return err
		}}
		parent.AddCommand(cmd)
		return cmd
	}
	add(root, "schema", tr("Show service schemas", "Показать схемы"), func(e cli.Engine) (cli.Report, error) { return e.Schema(ctx) })
	var projectName string
	initCmd := add(root, "init", tr("Initialize a project", "Создать файлы проекта"), func(e cli.Engine) (cli.Report, error) { return e.Init(ctx, projectName) })
	initCmd.Flags().StringVar(&projectName, "project", "", tr("project ID", "идентификатор проекта"))
	docs := &cobra.Command{Use: "docs", Short: tr("Generate reference documentation", "Генерация справочника")}
	root.AddCommand(docs)
	var referenceDir string
	generate := add(docs, "generate", tr("Generate schema reference", "Создать справочник схем"), func(e cli.Engine) (cli.Report, error) { return e.GenerateReference(ctx, referenceDir) })
	generate.Flags().StringVar(&referenceDir, "out", "", tr("relative output directory", "относительный каталог вывода"))
	add(root, "validate", tr("Validate HCL against schemas", "Проверить HCL по схемам"), func(e cli.Engine) (cli.Report, error) { return e.Validate(ctx) })
	var fmtCheck bool
	fmtCmd := add(root, "fmt", tr("Format local HCL", "Форматировать локальный HCL"), func(e cli.Engine) (cli.Report, error) {
		result, err := e.Format(ctx, fmtCheck)
		return cli.Report{Format: &result}, err
	})
	fmtCmd.Flags().BoolVar(&fmtCheck, "check", false, tr("check formatting without writing", "проверить формат без записи"))
	var migrationService, migrationFrom, migrationTo, migrationFile, migrationApproval, migrationOut string
	migrate := add(root, "migrate", tr("Preview or approve a schema migration", "Проверить или утвердить миграцию схемы"), func(e cli.Engine) (cli.Report, error) {
		if migrationFile != "" {
			p, err := readPlan(migrationFile)
			if err != nil || p.Migration == nil {
				return p, fmt.Errorf("invalid migration plan")
			}
			return p, e.ApplyMigration(ctx, *p.Migration, migrationApproval)
		}
		p, err := e.MigrationPlan(ctx, migrationService, migrationFrom, migrationTo)
		r := cli.Report{Project: p.Project, Migration: &p}
		if err != nil || migrationOut == "" {
			return r, err
		}
		b, err := json.MarshalIndent(response{Version: "1", Status: "ok", Result: r}, "", "  ")
		if err != nil {
			return r, err
		}
		f, err := os.OpenFile(migrationOut, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return r, err
		}
		_, err = f.Write(b)
		closeErr := f.Close()
		if err != nil {
			return r, err
		}
		return r, closeErr
	})
	migrate.Flags().StringVar(&migrationService, "service", "", tr("service name", "имя сервиса"))
	migrate.Flags().StringVar(&migrationFrom, "from", "", tr("source schema version", "исходная версия схемы"))
	migrate.Flags().StringVar(&migrationTo, "to", "", tr("target schema version", "целевая версия схемы"))
	migrate.Flags().StringVar(&migrationFile, "plan", "", tr("saved migration plan", "сохранённый план миграции"))
	migrate.Flags().StringVar(&migrationApproval, "approve", "", tr("approve exact migration ID", "утвердить идентификатор миграции"))
	migrate.Flags().StringVar(&migrationOut, "plan-out", "", tr("save preview to a new file", "сохранить предварительный план в новый файл"))
	add(root, "diff", tr("Review configuration changes", "Просмотреть изменения конфигурации"), func(e cli.Engine) (cli.Report, error) { return e.Diff(ctx) })
	var inspectService, inspectID string
	inspect := add(root, "inspect", tr("Inspect a service operation", "Проверить операцию сервиса"), func(e cli.Engine) (cli.Report, error) {
		op, err := e.Inspect(ctx, inspectService, inspectID)
		return cli.Report{Operation: &op}, err
	})
	inspect.Flags().StringVar(&inspectService, "service", "", tr("service name", "имя сервиса"))
	inspect.Flags().StringVar(&inspectID, "operation", "", tr("operation ID", "идентификатор операции"))
	var targets []string
	planCmd := add(root, "plan", tr("Preview changes", "Показать план"), func(e cli.Engine) (cli.Report, error) {
		if len(targets) > 0 {
			return e.PlanTarget(ctx, targets)
		}
		return e.Plan(ctx)
	})
	planCmd.Flags().StringSliceVar(&targets, "target", nil, tr("resource addresses", "адреса ресурсов"))
	var yes, dry bool
	var applyTargets []string
	var full, policyApprovals, replacements []string
	var planFile, runID string
	approvals := func() cli.Approvals {
		return cli.Approvals{Apply: yes, FullDeletion: full, Policies: policyApprovals, Replacements: replacements}
	}
	apply := add(root, "apply", tr("Apply an approved plan", "Применить утверждённый план"), func(e cli.Engine) (cli.Report, error) {
		var p cli.Report
		var err error
		if planFile != "" {
			p, err = readPlan(planFile)
		} else if len(applyTargets) > 0 {
			p, err = e.PlanTarget(ctx, applyTargets)
		} else {
			p, err = e.Plan(ctx)
		}
		if err != nil {
			return p, err
		}
		if dry {
			check, err := e.Preflight(ctx, p)
			p.Preflight = &check
			return p, err
		}
		if !yes {
			yes = confirm(p)
		}
		run, err := e.Apply(ctx, p, approvals())
		p.Run = &run
		return p, err
	})
	apply.Flags().BoolVar(&yes, "yes", false, tr("Approve the plan", "Утвердить план"))
	apply.Flags().BoolVar(&dry, "dry-run", false, tr("Preview without writes", "Проверить без записи"))
	apply.Flags().StringVar(&planFile, "plan", "", tr("Read JSON plan report", "Прочитать JSON-отчёт плана"))
	apply.Flags().StringSliceVar(&applyTargets, "target", nil, tr("resource addresses", "адреса ресурсов"))
	apply.Flags().StringSliceVar(&full, "confirm-delete", nil, tr("Approve full deletion for a service", "Подтвердить полное удаление в сервисе"))
	apply.Flags().StringSliceVar(&replacements, "approve-replace", nil, tr("approve replacement addresses", "утвердить замену по адресам"))
	apply.Flags().StringSliceVar(&policyApprovals, "approve-policy", nil, tr("Approve a policy", "Подтвердить политику"))
	var destroyYes, destroyDry bool
	var destroyFull, destroyPolicies []string
	destroy := add(root, "destroy", tr("Plan or remove all managed resources", "Спланировать или удалить все управляемые ресурсы"), func(e cli.Engine) (cli.Report, error) {
		p, err := e.DestroyPlan(ctx)
		if err != nil || destroyDry {
			return p, err
		}
		if !destroyYes {
			destroyYes = confirm(p)
		}
		run, err := e.Apply(ctx, p, cli.Approvals{Apply: destroyYes, FullDeletion: destroyFull, Policies: destroyPolicies})
		p.Run = &run
		return p, err
	})
	destroy.Flags().BoolVar(&destroyYes, "yes", false, tr("Approve destruction", "Утвердить удаление"))
	destroy.Flags().BoolVar(&destroyDry, "dry-run", false, tr("Preview without writes", "Показать план без записи"))
	destroy.Flags().StringSliceVar(&destroyFull, "confirm-delete", nil, tr("Approve full deletion for a service", "Подтвердить полное удаление в сервисе"))
	destroy.Flags().StringSliceVar(&destroyPolicies, "approve-policy", nil, tr("Approve a policy", "Подтвердить политику"))
	var resumeYes bool
	var resumeFull, resumePolicies, resumeReplacements []string
	resume := add(root, "resume", tr("Resume a journaled run", "Продолжить запуск по журналу"), func(e cli.Engine) (cli.Report, error) {
		run, err := e.Resume(ctx, runID, cli.Approvals{Apply: resumeYes, FullDeletion: resumeFull, Policies: resumePolicies, Replacements: resumeReplacements})
		return cli.Report{Run: &run}, err
	})
	resume.Flags().StringVar(&runID, "run", "", tr("Run ID", "Идентификатор запуска"))
	resume.Flags().BoolVar(&resumeYes, "yes", false, tr("Approve resumption", "Утвердить продолжение"))
	resume.Flags().StringSliceVar(&resumeFull, "confirm-delete", nil, tr("Approve full deletion for a service", "Подтвердить полное удаление в сервисе"))
	resume.Flags().StringSliceVar(&resumeReplacements, "approve-replace", nil, tr("approve replacement addresses", "утвердить замену по адресам"))
	resume.Flags().StringSliceVar(&resumePolicies, "approve-policy", nil, tr("Approve a policy", "Подтвердить политику"))
	var statusRun string
	statusCmd := add(root, "status", tr("Inspect a run", "Проверить состояние запуска"), func(e cli.Engine) (cli.Report, error) {
		run, err := e.Status(ctx, statusRun)
		return cli.Report{Run: &run}, err
	})
	statusCmd.Flags().StringVar(&statusRun, "run", "", tr("run ID", "идентификатор запуска"))
	var rollbackRun, rollbackOut string
	rollback := add(root, "rollback", tr("Plan manual compensation", "Спланировать ручной откат"), func(e cli.Engine) (cli.Report, error) {
		p, err := e.RollbackPlan(ctx, rollbackRun)
		if err != nil || rollbackOut == "" {
			return p, err
		}
		b, err := json.MarshalIndent(response{Version: "1", Status: "ok", Result: p}, "", "  ")
		if err != nil {
			return p, err
		}
		f, err := os.OpenFile(rollbackOut, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return p, err
		}
		_, err = f.Write(b)
		closeErr := f.Close()
		if err != nil {
			return p, err
		}
		return p, closeErr
	})
	rollback.Flags().StringVar(&rollbackRun, "run", "", tr("source run ID", "исходный запуск"))
	rollback.Flags().StringVar(&rollbackOut, "plan-out", "", tr("save plan to a new file", "сохранить план в новый файл"))
	var continueRun, continuePlan string
	var continueYes bool
	var continueFull, continuePolicies, continueReplacements []string
	continueCmd := add(root, "continue", tr("Approve a saved next wave", "Утвердить сохранённый следующий этап"), func(e cli.Engine) (cli.Report, error) {
		p, err := readPlan(continuePlan)
		if err != nil {
			return p, err
		}
		if !continueYes {
			continueYes = confirm(p)
		}
		run, err := e.Continue(ctx, continueRun, p, cli.Approvals{Apply: continueYes, FullDeletion: continueFull, Policies: continuePolicies, Replacements: continueReplacements})
		p.Run = &run
		return p, err
	})
	continueCmd.Flags().StringVar(&continueRun, "run", "", tr("run ID", "идентификатор запуска"))
	continueCmd.Flags().StringVar(&continuePlan, "plan", "", tr("saved plan report", "сохранённый план"))
	continueCmd.Flags().BoolVar(&continueYes, "yes", false, tr("approve next wave", "утвердить следующий этап"))
	continueCmd.Flags().StringSliceVar(&continueFull, "confirm-delete", nil, tr("approve full deletion", "утвердить полное удаление"))
	continueCmd.Flags().StringSliceVar(&continueReplacements, "approve-replace", nil, tr("approve replacement addresses", "утвердить замену по адресам"))
	continueCmd.Flags().StringSliceVar(&continuePolicies, "approve-policy", nil, tr("approve policy", "утвердить политику"))
	add(root, "doctor", tr("Check connections and manifest", "Проверить подключения и манифест"), func(e cli.Engine) (cli.Report, error) { return e.Doctor(ctx) })
	add(root, "drift", tr("Check external changes", "Проверить внешние изменения"), func(e cli.Engine) (cli.Report, error) {
		d, err := e.Drift(ctx)
		return cli.Report{Project: d.Project, Drift: &d}, err
	})
	var adoptService, adoptAddress, adoptKey, adoptRevision string
	var adoptYes bool
	adopt := add(root, "adopt", tr("Plan adoption of an existing object", "Спланировать принятие существующего объекта"), func(e cli.Engine) (cli.Report, error) {
		p, err := e.AdoptPlan(ctx, adoptService, adoptAddress, adoptKey, adoptRevision)
		if err != nil || !adoptYes {
			return p, err
		}
		run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
		p.Run = &run
		return p, err
	})
	adopt.Flags().StringVar(&adoptService, "service", "", tr("service name", "имя сервиса"))
	adopt.Flags().StringVar(&adoptAddress, "address", "", tr("resource address", "адрес ресурса"))
	adopt.Flags().StringVar(&adoptKey, "key", "", tr("resource key", "ключ ресурса"))
	adopt.Flags().StringVar(&adoptRevision, "revision", "", tr("source revision", "исходная ревизия"))
	adopt.Flags().BoolVar(&adoptYes, "yes", false, tr("approve adoption", "утвердить принятие"))
	var importService, importAddress, importKey string
	importCmd := add(root, "import", tr("Export an object as HCL", "Экспортировать объект в HCL"), func(e cli.Engine) (cli.Report, error) {
		h, err := e.Import(ctx, importService, importAddress, importKey)
		return cli.Report{HCL: h}, err
	})
	importCmd.Flags().StringVar(&importService, "service", "", tr("service name", "имя сервиса"))
	importCmd.Flags().StringVar(&importAddress, "address", "", tr("resource address", "адрес ресурса"))
	importCmd.Flags().StringVar(&importKey, "key", "", tr("resource key", "ключ ресурса"))
	var service, operation string
	var cancelYes bool
	cancelCmd := add(root, "cancel", tr("Request operation cancellation", "Запросить отмену операции"), func(e cli.Engine) (cli.Report, error) {
		op, err := e.Cancel(ctx, service, operation, cancelYes)
		return cli.Report{Operation: &op}, err
	})
	cancelCmd.Flags().StringVar(&service, "service", "", tr("service name", "имя сервиса"))
	cancelCmd.Flags().StringVar(&operation, "operation", "", tr("operation ID", "идентификатор операции"))
	cancelCmd.Flags().BoolVar(&cancelYes, "yes", false, tr("approve cancellation", "утвердить отмену"))
	events := &cobra.Command{Use: "events", Short: tr("Manage event delivery", "Управление доставкой событий")}
	root.AddCommand(events)
	var eventService, subscriber, eventID string
	var generation uint64
	var redriveYes bool
	letters := add(events, "dead-letters", tr("List dead letters", "Показать недоставленные события"), func(e cli.Engine) (cli.Report, error) {
		items, err := e.DeadLetters(ctx, eventService, subscriber)
		return cli.Report{DeadLetters: items}, err
	})
	letters.Flags().StringVar(&eventService, "service", "", tr("service name", "имя сервиса"))
	letters.Flags().StringVar(&subscriber, "subscriber", "", tr("subscriber ID", "идентификатор подписчика"))
	redrive := add(events, "redrive", tr("Redrive a dead letter", "Повторить доставку события"), func(e cli.Engine) (cli.Report, error) {
		d, err := e.Redrive(ctx, eventService, subscriber, eventID, generation, redriveYes)
		return cli.Report{Delivery: &d}, err
	})
	redrive.Flags().StringVar(&eventService, "service", "", tr("service name", "имя сервиса"))
	redrive.Flags().StringVar(&subscriber, "subscriber", "", tr("subscriber ID", "идентификатор подписчика"))
	redrive.Flags().StringVar(&eventID, "event", "", tr("event ID", "идентификатор события"))
	redrive.Flags().Uint64Var(&generation, "generation", 0, tr("delivery generation", "поколение доставки"))
	redrive.Flags().BoolVar(&redriveYes, "yes", false, tr("approve redrive", "утвердить повторную доставку"))
	dlq := &cobra.Command{Use: "dlq", Short: tr("Manage dead letters", "Управление недоставленными событиями")}
	events.AddCommand(dlq)
	dlqList := add(dlq, "list", tr("List dead letters", "Показать недоставленные события"), func(e cli.Engine) (cli.Report, error) {
		items, err := e.DeadLetters(ctx, eventService, subscriber)
		return cli.Report{DeadLetters: items}, err
	})
	dlqList.Flags().StringVar(&eventService, "service", "", tr("service name", "имя сервиса"))
	dlqList.Flags().StringVar(&subscriber, "subscriber", "", tr("subscriber ID", "идентификатор подписчика"))
	dlqRedrive := add(dlq, "redrive", tr("Redrive a dead letter", "Повторить доставку события"), func(e cli.Engine) (cli.Report, error) {
		d, err := e.Redrive(ctx, eventService, subscriber, eventID, generation, redriveYes)
		return cli.Report{Delivery: &d}, err
	})
	dlqRedrive.Flags().StringVar(&eventService, "service", "", tr("service name", "имя сервиса"))
	dlqRedrive.Flags().StringVar(&subscriber, "subscriber", "", tr("subscriber ID", "идентификатор подписчика"))
	dlqRedrive.Flags().StringVar(&eventID, "event", "", tr("event ID", "идентификатор события"))
	dlqRedrive.Flags().Uint64Var(&generation, "generation", 0, tr("delivery generation", "поколение доставки"))
	dlqRedrive.Flags().BoolVar(&redriveYes, "yes", false, tr("approve redrive", "утвердить повторную доставку"))
	manifest := &cobra.Command{Use: "manifest", Short: tr("Manage service identities", "Проверить или обновить манифест")}
	root.AddCommand(manifest)
	add(manifest, "check", tr("Check manifest", "Проверить манифест"), func(e cli.Engine) (cli.Report, error) { return e.Manifest(ctx, false) })
	add(manifest, "update", tr("Save manifest", "Сохранить манифест"), func(e cli.Engine) (cli.Report, error) { return e.Manifest(ctx, true) })
	if lang == "ru" {
		root.SetUsageTemplate(strings.NewReplacer("Usage:", "Использование:", "Available Commands:", "Доступные команды:", "Global Flags:", "Общие флаги:", "Flags:", "Флаги:", "Use \"", "Введите \"", "for more information about a command.", "для справки по команде.").Replace(root.UsageTemplate()))
	}
	err := root.ExecuteContext(ctx)
	if err != nil && !executed {
		for i, arg := range args {
			if arg == "--output=json" || arg == "--output" && i+1 < len(args) && args[i+1] == "json" {
				format = "json"
			}
		}
	}
	if err == nil && !executed {
		return 0
	}
	result := response{Version: "1", Status: "ok", Result: report}
	code := 0
	if err != nil {
		code = 1
		result.Status = "error"
		result.Error = err.Error()
		details := cli.DescribeError(err)
		result.Details = &details
	}
	if err == nil && report.Run != nil && report.Run.AwaitingApproval {
		code = 2
		result.Status = "awaiting_approval"
	}
	if errors.Is(err, cli.ErrDrift) {
		code = 2
	}
	if errors.Is(err, cli.ErrPreflightIncomplete) {
		code = 2
		result.Status = "incomplete"
	}
	if format == "json" {
		if report.Drift != nil {
			if json.NewEncoder(out).Encode(report.Drift) != nil {
				return 1
			}
			return code
		}
		if json.NewEncoder(out).Encode(result) != nil {
			return 1
		}
		return code
	}
	if err != nil && !errors.Is(err, cli.ErrDrift) && report.Doctor == nil && report.Preflight == nil && report.Drift == nil {
		fmt.Fprintln(errOut, tr("Error:", "Ошибка:"), err)
		if report.Run == nil {
			return code
		}
	}
	for _, skipped := range report.SkippedTemplates {
		fmt.Fprintln(out, tr("Skipped", "Пропущен"), skipped)
	}
	if report.HCL != "" {
		fmt.Fprint(out, report.HCL)
		return code
	}
	status := "OK"
	if err != nil {
		status = tr("Incomplete", "Не завершено")
	}
	title := tr("Project", "Проект") + " " + report.Project + " · " + status
	if tty(out) && os.Getenv("NO_COLOR") == "" {
		title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42")).Render(title)
	}
	fmt.Fprintln(out, title)
	if report.Drift != nil {
		for _, d := range report.Drift.Resources {
			fmt.Fprintln(out, d.ServiceID, d.Address, d.State, d.Changed, d.Ignored)
		}
		return code
	}
	if report.Operation != nil {
		fmt.Fprintln(out, report.Operation.ID, report.Operation.State)
		printPhases(out, report.Operation.Phases)
	}
	if report.Format != nil {
		for _, file := range report.Format.Changed {
			fmt.Fprintln(out, file)
		}
	}
	if report.Migration != nil {
		fmt.Fprintln(out, "Migration", report.Migration.ID)
		for _, ed := range report.Migration.Edits {
			fmt.Fprintln(out, ed.File, ed.Description)
		}
	}
	if report.Doctor != nil {
		for _, c := range report.Doctor.Checks {
			fmt.Fprintln(out, c.Service, c.Check, c.State, c.Reason)
			if c.Reason == "MANIFEST_MISMATCH" {
				fmt.Fprintln(out, tr("Check identities, then run", "Проверьте идентификаторы, затем выполните"), "crico manifest update")
			}
		}
	}
	if report.Preflight != nil {
		for _, c := range report.Preflight.Checks {
			fmt.Fprintln(out, c.Address, c.State, c.Reason)
		}
	}
	for _, d := range report.DeadLetters {
		fmt.Fprintln(out, d.Subscriber, d.Event.ID, d.State, d.Generation)
	}
	if report.Delivery != nil {
		fmt.Fprintln(out, report.Delivery.Subscriber, report.Delivery.Event.ID, report.Delivery.State)
	}
	if report.Run != nil {
		fmt.Fprintln(out, tr("Run", "Запуск"), report.Run.RunID, report.Run.States)
		for _, step := range report.Run.Steps {
			fmt.Fprintln(out, step.Address, step.State, step.OperationID, step.Failure)
			printPhases(out, step.Phases)
		}
		if report.Run.AwaitingApproval {
			fmt.Fprintln(out, tr("Awaiting approval", "Ожидает подтверждения"), report.Run.NextPlan)
		}
	}
	if len(report.Steps) > 0 {
		fmt.Fprintf(out, "%-18s %-30s %s\n", tr("Service", "Сервис"), tr("Resource", "Ресурс"), tr("Change", "Изменение"))
		for _, step := range report.Steps {
			fmt.Fprintf(out, "%-18s %-30s %s\n", step.Service, step.Address, strings.TrimSpace(strings.Join([]string{step.Change, step.ReplacementOrder, step.Reason}, " ")))
		}
		for _, group := range report.Groups {
			fmt.Fprintln(out, group.Mode, group.Service, strings.Join(group.Addresses, ", "))
		}
	} else if report.Run == nil && report.Doctor == nil && report.Preflight == nil && report.Format == nil && report.Migration == nil {
		data, _ := json.MarshalIndent(report.Schemas, "", "  ")
		fmt.Fprintln(out, string(data))
	}
	return code
}

// prompt reads one complete answer. A partial line at EOF is not approval.
func prompt(input io.Reader, out io.Writer, lang string, plan cli.Report) bool {
	fmt.Fprintln(out, plan.Project)
	for _, s := range plan.Steps {
		fmt.Fprintln(out, s.Service, s.Address, s.Change, s.ReplacementOrder, s.Reason)
	}
	for _, p := range plan.Policies {
		fmt.Fprintln(out, p.ID, p.Effect)
	}
	if lang == "ru" {
		fmt.Fprint(out, "Применить этот план? [да/нет] ")
	} else {
		fmt.Fprint(out, "Apply this plan? [yes/no] ")
	}
	answer, err := bufio.NewReader(input).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return err == nil && (answer == "yes" || lang == "ru" && answer == "да")
}

func printPhases(out io.Writer, phases []cli.OperationPhase) {
	for _, phase := range phases {
		fmt.Fprintln(out, phase.PhaseID, phase.Change, phase.State, phase.ResourceKey)
	}
}
