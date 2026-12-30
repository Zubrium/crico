package cli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type testCredential struct{}

func (testCredential) Headers(_ context.Context, id string) (http.Header, error) {
	if id != "valid" {
		return nil, errors.New("unavailable")
	}
	return http.Header{"X-Key": []string{"token"}}, nil
}

func TestSecretSourcesAndFileBoundaries(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "secret"), []byte("inside"), 0600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))
	t.Setenv("CRICO_SECRET_TEST", "environment")
	e := Engine{Adapters: testAdapters(), Dir: dir, SecretProviders: map[string]SecretProvider{
		"custom": SecretProviderFunc(func(_ context.Context, ref SecretRef) (string, error) { return ref.ID, nil }),
		"broken": SecretProviderFunc(func(context.Context, SecretRef) (string, error) { return "", errors.New("private error") }),
	}}
	for _, tc := range []struct {
		ref  SecretRef
		want string
	}{
		{SecretRef{Provider: "env", ID: "CRICO_SECRET_TEST"}, "environment"},
		{SecretRef{Provider: "file", ID: "secret"}, "inside"},
		{SecretRef{Provider: "custom", ID: "value"}, "value"},
	} {
		got, err := e.ResolveSecret(ctx, tc.ref)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	for _, ref := range []SecretRef{{Provider: "env", ID: "CRICO_MISSING_XX"}, {Provider: "file", ID: "link"},
		{Provider: "file", ID: outside}, {Provider: "file"}, {Provider: "unknown"}, {Provider: "broken"}} {
		_, err := e.ResolveSecret(ctx, ref)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "private error")
	}
	e.SecretDirs = []string{filepath.Dir(outside)}
	got, err := e.ResolveSecret(ctx, SecretRef{Provider: "file", ID: outside})
	require.NoError(t, err)
	require.Equal(t, "outside", got)
	_, err = e.describeFile("link")
	require.Error(t, err)
	e.FileDirs = []string{filepath.Dir(outside)}
	ref, err := e.describeFile("link")
	require.NoError(t, err)
	require.EqualValues(t, 7, ref.Size)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = e.ResolveSecret(cancelled, SecretRef{Provider: "env", ID: "CRICO_SECRET_TEST"})
	require.ErrorIs(t, err, context.Canceled)
}

func TestConnectionCredentialPinning(t *testing.T) {
	t.Setenv("CRICO_SERVICE_STORAGE_URL", "")
	t.Setenv("CRICO_SERVICE_STORAGE_SOCKET", "")
	base := Connection{Socket: "service.sock", TokenEnv: "TOKEN", RecipientServiceID: "storage", CredentialAddress: "service.sock"}
	e := Engine{Adapters: testAdapters()}
	_, err := e.connection("storage", base)
	require.NoError(t, err)
	e.Connections = map[string]Connection{"storage": {Socket: "other.sock"}}
	_, err = e.connection("storage", base)
	require.Error(t, err)
	e.Connections = map[string]Connection{"storage": {Socket: "other.sock", CredentialAddress: "other.sock"}}
	_, err = e.connection("storage", base)
	require.NoError(t, err)
	_, err = (Engine{Adapters: testAdapters()}).connection("storage", Connection{Socket: "s", TokenEnv: "A", APIKeyEnv: "B"})
	require.Error(t, err)
	_, err = (Engine{Adapters: testAdapters()}).connection("storage", Connection{Socket: "s", BasicUserEnv: "A"})
	require.Error(t, err)
}
