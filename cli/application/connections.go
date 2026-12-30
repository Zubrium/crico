package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	config "github.com/Zubrium/crico/cli/domain"
	transport "github.com/Zubrium/crico/cli/domain"
)

// Connection can override individual settings from crico.yaml and environment.
type Connection = config.Connection
type CredentialProvider interface {
	Headers(context.Context, string) (http.Header, error)
}

var headerName = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")

func mergeConnection(base, over Connection) Connection {
	if over.Socket != "" {
		base.Socket, base.URL = over.Socket, ""
	}
	if over.URL != "" {
		base.URL, base.Socket = over.URL, ""
	}
	for _, pair := range []struct {
		dst *string
		src string
	}{
		{&base.Timeout, over.Timeout}, {&base.TokenEnv, over.TokenEnv}, {&base.RecipientServiceID, over.RecipientServiceID},
		{&base.CAFile, over.CAFile}, {&base.CredentialAddress, over.CredentialAddress},
		{&base.BasicUserEnv, over.BasicUserEnv}, {&base.BasicPasswordEnv, over.BasicPasswordEnv},
		{&base.APIKeyEnv, over.APIKeyEnv}, {&base.APIKeyHeader, over.APIKeyHeader},
		{&base.ClientCertFile, over.ClientCertFile}, {&base.ClientKeyFile, over.ClientKeyFile},
		{&base.AuthProvider, over.AuthProvider}, {&base.CredentialID, over.CredentialID},
	} {
		if pair.src != "" {
			*pair.dst = pair.src
		}
	}
	return base
}
func (e Engine) load() (config.Config, error) {
	c, err := e.loadConfig(e.Dir)
	if err != nil {
		return c, err
	}
	if c.Settings.Services == nil {
		c.Settings.Services = map[string]Connection{}
	}
	for name := range c.Services {
		x, err := e.connection(name, mergeConnection(c.Services[name].Connection, c.Settings.Services[name]))
		if err != nil {
			return c, err
		}
		c.Settings.Services[name] = x
	}
	return c, nil
}
func (e Engine) connection(name string, base Connection) (Connection, error) {
	env := "CRICO_SERVICE_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name)) + "_"
	v := Connection{Timeout: os.Getenv(env + "TIMEOUT"), Socket: os.Getenv(env + "SOCKET"), URL: os.Getenv(env + "URL"), TokenEnv: os.Getenv(env + "TOKEN_ENV"),
		RecipientServiceID: os.Getenv(env + "RECIPIENT_SERVICE_ID"), CAFile: os.Getenv(env + "CA_FILE"),
		CredentialAddress: os.Getenv(env + "CREDENTIAL_ADDRESS"), BasicUserEnv: os.Getenv(env + "BASIC_USER_ENV"),
		BasicPasswordEnv: os.Getenv(env + "BASIC_PASSWORD_ENV"), APIKeyEnv: os.Getenv(env + "API_KEY_ENV"),
		APIKeyHeader: os.Getenv(env + "API_KEY_HEADER"), ClientCertFile: os.Getenv(env + "CLIENT_CERT_FILE"),
		ClientKeyFile: os.Getenv(env + "CLIENT_KEY_FILE"), AuthProvider: os.Getenv(env + "AUTH_PROVIDER"),
		CredentialID: os.Getenv(env + "CREDENTIAL_ID")}
	if v.Socket != "" && v.URL != "" {
		return Connection{}, fmt.Errorf("conflicting transport overrides for %s", name)
	}
	x := mergeConnection(mergeConnection(base, v), e.Connections[name])
	if x.Timeout != "" {
		d, err := time.ParseDuration(x.Timeout)
		if err != nil || d <= 0 {
			return Connection{}, &ConfigError{Reason: "invalid timeout for " + name}
		}
	}
	if x.AuthProvider != "" && e.CredentialProviders[x.AuthProvider] == nil {
		return Connection{}, &ConfigError{Reason: "unknown credential provider"}
	}
	if (x.Socket == "") == (x.URL == "") {
		return Connection{}, fmt.Errorf("exactly one connection address required for %s", name)
	}
	methods := 0
	for _, enabled := range []bool{x.TokenEnv != "", x.BasicUserEnv != "" || x.BasicPasswordEnv != "", x.APIKeyEnv != "", x.AuthProvider != ""} {
		if enabled {
			methods++
		}
	}
	if methods > 1 || (x.BasicUserEnv == "") != (x.BasicPasswordEnv == "") || (x.ClientCertFile == "") != (x.ClientKeyFile == "") || x.AuthProvider != "" && x.CredentialID == "" {
		return Connection{}, fmt.Errorf("invalid authentication configuration for %s", name)
	}
	if methods > 0 || x.ClientCertFile != "" {
		address := x.URL
		if x.Socket != "" {
			address = x.Socket
		}
		if x.RecipientServiceID == "" || x.CredentialAddress != address {
			return Connection{}, fmt.Errorf("credential recipient or address mismatch for %s", name)
		}
	}
	return x, nil
}
func (e Engine) endpoint(ctx context.Context, c config.Config, name, method string, params any) (transport.Endpoint, error) {
	x := c.Settings.Services[name]
	ep := transport.Endpoint{Socket: x.Socket, URL: x.URL, CAFile: x.CAFile, ClientCertFile: x.ClientCertFile, ClientKeyFile: x.ClientKeyFile}
	if x.Timeout != "" {
		ep.Timeout, _ = time.ParseDuration(x.Timeout)
	}
	for _, path := range []*string{&ep.Socket, &ep.CAFile, &ep.ClientCertFile, &ep.ClientKeyFile} {
		if *path != "" && !filepath.IsAbs(*path) {
			*path = filepath.Join(e.Dir, *path)
		}
	}
	authenticated := x.TokenEnv != "" || x.BasicUserEnv != "" || x.APIKeyEnv != "" || x.AuthProvider != "" || x.ClientCertFile != ""
	if method != "discovery" && authenticated {
		m, ok := params.(map[string]any)
		if !ok || m["service_id"] != x.RecipientServiceID {
			return transport.Endpoint{}, fmt.Errorf("credential recipient mismatch for %s", name)
		}
		resolve := func(key string) (string, error) { return e.ResolveSecret(ctx, SecretRef{Provider: "env", ID: key}) }
		var err error
		if x.TokenEnv != "" {
			ep.Token, err = resolve(x.TokenEnv)
			if err != nil || ep.Token == "" {
				return transport.Endpoint{}, fmt.Errorf("credential unavailable for %s", name)
			}
		}
		if x.BasicUserEnv != "" {
			ep.BasicUser, err = resolve(x.BasicUserEnv)
			if err != nil || ep.BasicUser == "" {
				return transport.Endpoint{}, fmt.Errorf("credential unavailable for %s", name)
			}
			ep.BasicPassword, err = resolve(x.BasicPasswordEnv)
			if err != nil {
				return transport.Endpoint{}, fmt.Errorf("credential unavailable for %s", name)
			}
		}
		if x.APIKeyEnv != "" {
			header := x.APIKeyHeader
			if header == "" {
				header = "X-API-Key"
			}
			if !headerName.MatchString(header) || strings.EqualFold(header, "Host") || strings.EqualFold(header, "Authorization") {
				return transport.Endpoint{}, fmt.Errorf("invalid API key header")
			}
			key, err := resolve(x.APIKeyEnv)
			if err != nil || key == "" {
				return transport.Endpoint{}, fmt.Errorf("credential unavailable for %s", name)
			}
			ep.Headers = make(http.Header)
			http.Header(ep.Headers).Set(header, key)
		}
		if x.AuthProvider != "" {
			provider, ok := e.CredentialProviders[x.AuthProvider]
			if !ok || provider == nil {
				return transport.Endpoint{}, &ConfigError{Reason: "unknown credential provider"}
			}
			headers, err := provider.Headers(ctx, x.CredentialID)
			if err != nil {
				return transport.Endpoint{}, fmt.Errorf("credential unavailable for %s", name)
			}
			ep.Headers = headers.Clone()
		}
	}
	return ep, nil
}

func (e Engine) call(ctx context.Context, c config.Config, name, method string, params any, dst any) error {
	ep, err := e.endpoint(ctx, c, name, method, params)
	if err != nil {
		return err
	}
	return e.callRPC(ctx, ep, method, params, dst)
}

// ConfigError identifies an invalid in-process extension or setting.
type ConfigError struct{ Reason string }

func (e *ConfigError) Error() string { return e.Reason }

// RegisterSecretProvider registers an extension before the Engine is used.
func (e *Engine) RegisterSecretProvider(name string, p SecretProvider) error {
	if name == "" || name == "env" || name == "file" || name == "service" || p == nil {
		return &ConfigError{"invalid secret provider"}
	}
	if _, exists := e.SecretProviders[name]; exists {
		return &ConfigError{"duplicate secret provider"}
	}
	if e.SecretProviders == nil {
		e.SecretProviders = map[string]SecretProvider{}
	}
	e.SecretProviders[name] = p
	return nil
}

// RegisterCredentialProvider registers an extension before the Engine is used.
func (e *Engine) RegisterCredentialProvider(name string, p CredentialProvider) error {
	if name == "" || p == nil {
		return &ConfigError{"invalid credential provider"}
	}
	if _, exists := e.CredentialProviders[name]; exists {
		return &ConfigError{"duplicate credential provider"}
	}
	if e.CredentialProviders == nil {
		e.CredentialProviders = map[string]CredentialProvider{}
	}
	e.CredentialProviders[name] = p
	return nil
}
