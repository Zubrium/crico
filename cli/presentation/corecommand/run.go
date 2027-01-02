// Package corecommand provides the Core configuration command line.
package corecommand

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	app "github.com/Zubrium/crico/cli/application/coreconfig"
	d "github.com/Zubrium/crico/cli/domain/coreconfig"
	infra "github.com/Zubrium/crico/cli/infrastructure/coreconfig"
)

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, "crico describe|read|plan|apply [flags]\nUse crico COMMAND --help for flags.")
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "expected describe, read, plan or apply")
		return 2
	}
	cmd := args[0]
	switch cmd {
	case "describe", "read", "plan", "apply":
	default:
		fmt.Fprintln(stderr, "expected describe, read, plan or apply")
		return 2
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "", "Core HTTPS endpoint")
	system := fs.String("system", "", "expected system ID")
	ca := fs.String("ca", "", "server CA PEM")
	cert := fs.String("cert", "", "client certificate PEM")
	key := fs.String("key", "", "client private key PEM")
	token := fs.String("token-env", "", "Core credential variable name")
	envfile := fs.String("env-file", "", "explicit dotenv file")
	process := fs.Bool("allow-env", false, "allow process environment to override dotenv")
	timeout := fs.Duration("timeout", 0, "RPC timeout")
	file := fs.String("file", "", "HCL source file")
	plan := fs.String("plan", "", "saved plan file")
	output := fs.String("out", "", "new plan file")
	source := fs.String("source", "", "actual, configuration or operation")
	address := fs.String("address", "", "resource address")
	operation := fs.String("operation", "", "operation ID")
	yes := fs.Bool("yes", false, "approve applying the saved plan")
	if e := fs.Parse(args[1:]); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		return 2
	}
	fail := func(e error) int { fmt.Fprintln(stderr, e); return 1 }
	env, e := infra.Environment(*envfile, *process)
	if e != nil {
		return fail(e)
	}
	if *token == "" || env[*token] == "" {
		return fail(errors.New("Core credential variable is missing"))
	}
	client, e := infra.New(infra.Options{URL: *url, SystemID: *system, CAFile: *ca, CertificateFile: *cert, KeyFile: *key, Token: env[*token], Timeout: *timeout})
	if e != nil {
		return fail(e)
	}
	write := func(v any) int {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if enc.Encode(v) != nil {
			return 1
		}
		return 0
	}
	switch cmd {
	case "describe":
		desc, e := client.Describe(ctx)
		if e != nil {
			return fail(e)
		}
		return write(desc)
	case "read":
		if (*source == "operation" && (*operation == "" || *address != "")) || ((*source == "actual" || *source == "configuration") && (*address == "" || *operation != "")) || (*source != "operation" && *source != "actual" && *source != "configuration") {
			return fail(errors.New("explicit valid read source and identifier required"))
		}
		result, e := client.Read(ctx, d.ReadRequest{Source: *source, Address: *address, OperationID: *operation})
		if e != nil {
			return fail(e)
		}
		return write(result)
	case "plan", "apply":
		if *file == "" || cmd == "plan" && *output == "" || cmd == "apply" && (*plan == "" || !*yes) {
			return fail(errors.New("HCL, plan path and explicit apply approval are required"))
		}
		desc, e := client.Describe(ctx)
		if e != nil {
			return fail(e)
		}
		src, e := infra.Load(*file, desc, env)
		if e != nil {
			return fail(e)
		}
		if cmd == "plan" {
			p, e := app.Plan(ctx, client, *system, src.Resources)
			if e != nil {
				return fail(e)
			}
			p.InputsMAC, e = infra.InputsMAC(*key, *system, src.Resources)
			if e != nil {
				return fail(e)
			}
			// Never print permissions or resolved values.
			summary := make([]map[string]any, 0, len(p.Resources))
			bad := false
			for _, r := range p.Resources {
				diags := make([]map[string]string, 0, len(r.Diagnostics))
				for _, d := range r.Diagnostics {
					bad = true
					diags = append(diags, map[string]string{"code": d.Code, "level": d.Level, "location": src.Location(r.Address, d.Path)})
				}
				summary = append(summary, map[string]any{"address": r.Address, "action": r.Action, "diagnostics": diags})
			}
			if bad {
				write(summary)
				return 1
			}
			b, e := json.MarshalIndent(p, "", "  ")
			if e != nil {
				return fail(e)
			}
			f, e := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return fail(errors.New("cannot create new plan file"))
			}
			_, e = f.Write(b)
			if e == nil {
				e = f.Sync()
			}
			ce := f.Close()
			if e != nil || ce != nil {
				return fail(errors.New("cannot write plan"))
			}
			return write(summary)
		}
		b, e := os.ReadFile(*plan)
		if e != nil {
			return fail(errors.New("cannot read plan"))
		}
		var p d.PlannedFile
		if json.Unmarshal(b, &p) != nil {
			return fail(errors.New("invalid plan"))
		}
		ids := make(map[string]string, len(p.Resources))
		for _, r := range p.Resources {
			ids[r.Address] = r.OperationID
		}
		for i := range src.Resources {
			src.Resources[i].OperationID = ids[src.Resources[i].Address]
		}
		mac, e := infra.InputsMAC(*key, *system, src.Resources)
		if e != nil || p.InputsMAC == "" || !hmac.Equal([]byte(mac), []byte(p.InputsMAC)) {
			return fail(errors.New("plan inputs or client key changed"))
		}
		journal := &infra.Journal{Path: *plan + ".run.json"}
		run, e := app.Execute(ctx, client, *system, p, src.Resources, journal)
		if e != nil {
			if run.States != nil {
				_ = write(run)
			}
			return fail(e)
		}
		return write(run)
	default:
		return fail(errors.New("unknown command"))
	}
}
