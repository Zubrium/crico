package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConnectionTimeoutAndRegistration(t *testing.T) {
	e := Engine{Adapters: testAdapters(), Dir: t.TempDir(), Connections: map[string]Connection{"a": {Socket: "flag.sock"}}}
	ctx := context.Background()
	_, err := e.Init(ctx, "shop")
	require.NoError(t, err)
	report, err := e.Init(ctx, "shop")
	require.NoError(t, err)
	require.Equal(t, []string{"main.hcl", "crico.yaml"}, report.SkippedTemplates)
	require.NoError(t, os.WriteFile(filepath.Join(e.Dir, "main.hcl"), []byte("project \"shop\" {}\nservice \"a\" {\n schema_version=\"1\"\n timeout=\"2s\"\n}\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(e.Dir, "crico.yaml"), []byte("services: {a: {socket: file.sock, timeout: 500ms}}"), 0600))
	t.Setenv("CRICO_SERVICE_A_SOCKET", "env.sock")
	t.Setenv("CRICO_SERVICE_A_TIMEOUT", "")
	c, err := e.load()
	require.NoError(t, err)
	ep, err := e.endpoint(ctx, c, "a", "discovery", nil)
	require.NoError(t, err)
	require.Equal(t, 500*time.Millisecond, ep.Timeout)
	require.Equal(t, filepath.Join(e.Dir, "flag.sock"), ep.Socket)
	t.Setenv("CRICO_SERVICE_A_TIMEOUT", "0s")
	_, err = e.load()
	var ce *ConfigError
	require.ErrorAs(t, err, &ce)
	t.Setenv("CRICO_SERVICE_A_TIMEOUT", "")
	_, err = e.connection("a", Connection{AuthProvider: "absent", CredentialID: "test"})
	require.ErrorAs(t, err, &ce)
	require.NoError(t, e.RegisterCredentialProvider("custom", testCredential{}))
	require.ErrorAs(t, e.RegisterCredentialProvider("custom", testCredential{}), &ce)
	p := SecretProviderFunc(func(context.Context, SecretRef) (string, error) { return "abc", nil })
	require.NoError(t, e.RegisterSecretProvider("vault", p))
	require.ErrorAs(t, e.RegisterSecretProvider("vault", p), &ce)
	require.ErrorAs(t, e.RegisterSecretProvider("env", p), &ce)
	require.ErrorAs(t, e.RegisterCredentialProvider("", nil), &ce)
}
