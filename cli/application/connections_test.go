package cli

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	config "github.com/Zubrium/crico/cli/domain"
	"github.com/stretchr/testify/require"
)

func TestEndpointCredentials(t *testing.T) {
	ctx := context.Background()
	t.Setenv("TOKEN_TEST", "token")
	t.Setenv("USER_TEST", "user")
	t.Setenv("PASSWORD_TEST", "password")
	t.Setenv("KEY_TEST", "key")
	e := Engine{Adapters: testAdapters(), Dir: t.TempDir(), CredentialProviders: map[string]CredentialProvider{"custom": testCredential{}}}
	for _, tc := range []struct {
		conn  Connection
		check func(string, string, http.Header) bool
	}{
		{Connection{TokenEnv: "TOKEN_TEST"}, func(token, user string, h http.Header) bool { return token == "token" }},
		{Connection{BasicUserEnv: "USER_TEST", BasicPasswordEnv: "PASSWORD_TEST"}, func(token, user string, h http.Header) bool { return user == "user" }},
		{Connection{APIKeyEnv: "KEY_TEST"}, func(token, user string, h http.Header) bool { return h.Get("X-API-Key") == "key" }},
		{Connection{APIKeyEnv: "KEY_TEST", APIKeyHeader: "X-Custom"}, func(token, user string, h http.Header) bool { return h.Get("X-Custom") == "key" }},
		{Connection{AuthProvider: "custom", CredentialID: "valid"}, func(token, user string, h http.Header) bool { return h.Get("X-Key") == "token" }},
	} {
		tc.conn.Socket, tc.conn.RecipientServiceID, tc.conn.CredentialAddress = "service.sock", "storage", "service.sock"
		c := config.Config{Settings: config.Settings{Services: map[string]Connection{"storage": tc.conn}}}
		ep, err := e.endpoint(ctx, c, "storage", "changes.plan", map[string]any{"service_id": "storage"})
		require.NoError(t, err)
		require.Equal(t, filepath.Join(e.Dir, "service.sock"), ep.Socket)
		require.True(t, tc.check(ep.Token, ep.BasicUser, ep.Headers))
		_, err = e.endpoint(ctx, c, "storage", "changes.plan", map[string]any{"service_id": "other"})
		require.Error(t, err)
	}
	for _, conn := range []Connection{
		{TokenEnv: "MISSING_TEST", RecipientServiceID: "storage"},
		{APIKeyEnv: "KEY_TEST", APIKeyHeader: "Authorization", RecipientServiceID: "storage"},
		{AuthProvider: "missing", CredentialID: "valid", RecipientServiceID: "storage"},
		{AuthProvider: "custom", CredentialID: "invalid", RecipientServiceID: "storage"},
	} {
		c := config.Config{Settings: config.Settings{Services: map[string]Connection{"storage": conn}}}
		_, err := e.endpoint(ctx, c, "storage", "changes.plan", map[string]any{"service_id": "storage"})
		require.Error(t, err)
	}
}
