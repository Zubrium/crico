package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/Zubrium/crico/cli/domain"
	"github.com/zclconf/go-cty/cty"
)

// ConfigSource reads configuration and evaluates expressions without applying changes.
type ConfigSource interface {
	Load(string) (domain.Config, error)
	ReadYAML(string, any) error
	Evaluate(domain.Config, domain.Declaration, map[string]map[string]cty.Value, ...map[string]domain.BlockSpec) (map[string]cty.Value, error)
}

// RPCClient performs requests and file transfers to product services.
type RPCClient interface {
	Call(context.Context, domain.Endpoint, string, any, any) error
	Upload(context.Context, domain.Endpoint, string, io.Reader, int64) error
}

// JournalStore persists run records before requests are sent.
type JournalStore interface {
	Read(string) ([]byte, error)
	Write(string, []byte) error
}

type Adapters struct {
	Journal JournalStore
	Config  ConfigSource
	RPC     RPCClient
}

func (e Engine) loadConfig(path string) (domain.Config, error) {
	if e.Adapters.Config == nil {
		return domain.Config{}, errors.New("configuration adapter required")
	}
	return e.Adapters.Config.Load(path)
}
func (e Engine) readYAML(path string, dst any) error {
	if e.Adapters.Config == nil {
		return errors.New("configuration adapter required")
	}
	return e.Adapters.Config.ReadYAML(path, dst)
}
func (e Engine) evaluateConfig(c domain.Config, r domain.Declaration, outputs map[string]map[string]cty.Value, specs ...map[string]domain.BlockSpec) (map[string]cty.Value, error) {
	if e.Adapters.Config == nil {
		return nil, errors.New("configuration adapter required")
	}
	return e.Adapters.Config.Evaluate(c, r, outputs, specs...)
}
func (e Engine) callRPC(ctx context.Context, ep domain.Endpoint, method string, params, dst any) error {
	if e.Adapters.RPC == nil {
		return errors.New("RPC adapter required")
	}
	return e.Adapters.RPC.Call(ctx, ep, method, params, dst)
}
func (e Engine) uploadRPC(ctx context.Context, ep domain.Endpoint, path string, body io.Reader, size int64) error {
	if e.Adapters.RPC == nil {
		return errors.New("RPC adapter required")
	}
	return e.Adapters.RPC.Upload(ctx, ep, path, body, size)
}

func (e Engine) readJournal(path string) ([]byte, error) {
	if e.Adapters.Journal == nil {
		return nil, errors.New("journal adapter required")
	}
	return e.Adapters.Journal.Read(path)
}
func (e Engine) writeJournal(path string, j journal) error {
	if e.Adapters.Journal == nil {
		return errors.New("journal adapter required")
	}
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return e.Adapters.Journal.Write(path, b)
}
