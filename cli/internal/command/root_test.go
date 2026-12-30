package command

import (
	"bytes"
	"context"
	"github.com/Zubrium/crico/cli/internal/testservice"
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
