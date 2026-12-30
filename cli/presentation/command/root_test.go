package command

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/infrastructure/testservice"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCommands(t *testing.T) {
	d := testservice.Start(t, "../../..")
	t.Setenv("CRICO_LANG", "ru")
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"schema"}, "Проект", 0},
		{[]string{"manifest", "update"}, "Проект", 0},
		{[]string{"manifest", "check"}, "Проект", 0},
		{[]string{"doctor"}, "Проект", 0},
		{[]string{"validate", "--lang=en"}, "Project", 0},
		{[]string{"plan", "--lang", "en"}, "create", 0},
		{[]string{"plan", "--output", "json"}, `"status":"ok"`, 0},
		{[]string{"plan", "--lang", "de", "--output", "json"}, `"status":"error"`, 1},
		{[]string{"--help"}, "Crico", 0},
	} {
		var out, stderr bytes.Buffer
		code := Run(context.Background(), append([]string{"--dir", d}, tc.args...), &out, &stderr, "test")
		require.Equal(t, tc.code, code, stderr.String())
		require.Contains(t, out.String(), tc.want)
		require.NotContains(t, out.String(), "\x1b")
	}
}

func TestCommandSafetyAndLocalFiles(t *testing.T) {
	d := testservice.Start(t, "../../..")
	for _, args := range [][]string{
		{"apply", "--plan", "missing"}, {"destroy", "--yes"},
		{"resume", "--run", "../bad"}, {"status", "--run", "../bad"},
		{"continue", "--run", "missing", "--plan", "missing"},
		{"rollback", "--run", "missing"}, {"adopt"},
		{"cancel", "--service", "storage"}, {"events", "redrive"},
		{"events", "dlq", "redrive"}, {"migrate"},
		{"plan", "--parallelism", "0"},
		{"plan", "--service-url", "storage=https://example.test", "--service-socket", "storage=demo.sock"},
	} {
		t.Run(args[0]+"/"+args[len(args)-1], func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := Run(context.Background(), append([]string{"--dir", d, "--output", "json"}, args...), &out, &stderr, "test")
			require.Equal(t, 1, code, out.String()+stderr.String())
			require.Contains(t, out.String(), `"status":"error"`)
		})
	}
	var out, stderr bytes.Buffer
	require.Zero(t, Run(context.Background(), []string{"--dir", t.TempDir(), "init", "--project", "test"}, &out, &stderr, "test"))
	out.Reset()
	require.Zero(t, Run(context.Background(), []string{"--dir", d, "fmt"}, &out, &stderr, "test"))
}

func TestApprovalPromptAndMachineErrors(t *testing.T) {
	for _, tc := range []struct {
		lang, answer string
		want         bool
	}{
		{"ru", "да\n", true}, {"ru", "нет\n", false}, {"en", "yes\n", true}, {"en", "yes", false}, {"ru", "", false},
	} {
		var out bytes.Buffer
		require.Equal(t, tc.want, prompt(bytes.NewBufferString(tc.answer), &out, tc.lang, cli.Report{Project: "shop", Steps: []cli.Step{{Address: "bucket.example", Change: "create"}}, Policies: []cli.Decision{{ID: "safe", Effect: "allow"}}}))
		require.Contains(t, out.String(), "bucket.example")
		require.Equal(t, 1, bytes.Count(out.Bytes(), []byte("?")))
	}
	var out, stderr bytes.Buffer
	require.Equal(t, 1, Run(context.Background(), []string{"invalid", "--output", "json"}, &out, &stderr, "test"))
	require.True(t, json.Valid(out.Bytes()), out.String())
	out.Reset()
	require.Zero(t, Run(context.Background(), []string{"apply", "--lang", "ru", "--help"}, &out, &stderr, "test"))
	require.Contains(t, out.String(), "утвердить замену")
}

func TestDoctorAndInitDiagnostics(t *testing.T) {
	ctx := context.Background()
	d := testservice.Start(t, "../../..")
	var out, stderr bytes.Buffer
	command := func(args ...string) int {
		out.Reset()
		stderr.Reset()
		return Run(ctx, append([]string{"--dir", d, "--lang", "ru"}, args...), &out, &stderr, "test")
	}
	require.Equal(t, 1, command("doctor"))
	require.Contains(t, out.String(), "crico manifest update")
	require.Zero(t, command("init", "--project", "shop"))
	require.Contains(t, out.String(), "crico.yaml")
	require.Zero(t, command("manifest", "update"))
	require.Zero(t, command("doctor", "--service-timeout", "storage=2s"))
	require.Equal(t, 1, command("doctor", "--service-timeout", "storage=invalid"))
	require.Contains(t, out.String(), "INVALID_CONNECTION")
	require.Equal(t, 1, command("doctor", "--service-socket", "storage=missing.sock"))
	require.Contains(t, out.String(), "DISCOVERY_FAILED")
	printPhases(&out, []cli.OperationPhase{{PhaseID: "phase1", Change: "create", State: "succeeded"}})
	require.Contains(t, out.String(), "phase1 create succeeded")
}
