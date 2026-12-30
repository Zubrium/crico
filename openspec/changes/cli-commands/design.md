# Команды crico и отчёты

## Контекст и зависимости

Предоставить единый набор операций в библиотеке, терминале и CI. Требуемые результаты — [cli-execution](../cli-execution/proposal.md), [sdk-events](../sdk-events/proposal.md).

## Решение

Оболочка переводит флаги в вызовы Engine. Диагностика отделена от JSON в stdout. Генератор справочника использует только разрешённую схему.

## Проверка границы

При условии «вызван drift --output json только с игнорируемыми отклонениями» ожидается результат «команда выводит один JSON-документ и возвращает 0». Контроль отказа — при проверке потерян доступ к другому сервису. В этом случае отчёт помечен неполным и команда возвращает ошибку.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-cli-commands/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень cli/. Использовать github.com/spf13/cobra для команд и встроенные каталоги сообщений ru и en. Предлагаемые флаги --lang auto|ru|en и --color auto|always|never относятся к оболочке. Выбор языка и представление не влияют на форму плана, область согласия и результат проверки прав.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `cmd/crico/main.go и internal/command/root.go`

`NewRoot(engine, streams, env) *cobra.Command, Run(ctx, args) int`

Создать дерево Cobra для каждого вызова. Передать аргументы и потоки явно, использовать ExecuteContext. Централизованно напечатать результат один раз, исключить повтор ошибки Cobra. Только main завершает процесс.

**Проверка RootIsolation.** Многократный запуск с разными флагами не сохраняет предыдущие значения и не вызывает os.Exit в библиотеке.

### 2. `internal/command/{project,inspect,apply,operations,events}.go`

`BindFlags, ValidateArgs, RunE`

Связать команды с Engine. Проверить несовместимые флаги до сетевых вызовов. Различить код обычной ошибки, частичный запуск, ожидание согласия и специальные результаты drift и dry-run.

**Проверка NoPromptInCI.** При отсутствии терминала и обязательного согласия ввод не читается, возвращаются причина и ожидающий план.

### 3. `internal/i18n/{locale,catalog}.go и internal/i18n/locales/{ru,en}.yaml`

`ResolveLocale, Catalog.Text(key, args), LocalizeDiagnostic`

Предлагаемый приоритет — --lang, CRICO_LANG, LC_ALL, LC_MESSAGES, LANG, язык ОС, затем en. Удалить кодировку и модификатор, нормализовать ru_RU и en-US. Явное неизвестное значение флага даёт ошибку. Не переводить команды, коды и имена ресурсов.

**Проверка LanguageMatrix.** ru_RU.UTF-8 выбирает ru, --lang en при русской локали выбирает en. Наборы ключей и параметров подстановки каталогов совпадают.

### 4. `internal/output/{table,progress,json}.go`

`RenderOptions, Renderer, Progress, WriteReport`

Выбирать таблицу по ширине терминала, дублировать цвет текстом. Прогресс выводить только на интерактивный stderr в текстовом режиме. При перенаправлении подавлять анимацию и ANSI. NO_COLOR отключает автоматическую окраску. В JSON не писать подсказки в stdout.

**Проверка StreamMatrix.** Для apply в двух локалях, TTY, pipe и --output json проверяются один JSON-документ, отсутствие ANSI в данных, одинаковый код завершения и финальные состояния.

## Проект типов Go

```go
type Streams struct {
    In io.Reader
    Out, Err io.Writer
    InteractiveIn, InteractiveOut, InteractiveErr bool
}
type RootFactory func(cli.Engine, Streams, Environment) *cobra.Command
type Renderer interface {
    WriteReport(io.Writer, Report) error
    WriteDiagnostic(io.Writer, cli.Diagnostic) error
}
```

## Терминальная оболочка

Lip Gloss оформляет таблицы и текст. Внутренний адаптер Progress с методами Start, Update и Stop изолирует библиотеку индикаторов от Engine. Вопросы читаются стандартным bufio.Reader из Streams.In. Не запускать индикатор при перенаправлении любого из выходных потоков или в JSON. Завершать его до чтения ответа, сообщения об ошибке или возврата из команды.
