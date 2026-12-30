// Package presentation assembles the CLI engine with its standard adapters.
package presentation

import (
	cli "github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/infrastructure/config"
	"github.com/Zubrium/crico/cli/infrastructure/journal"
	"github.com/Zubrium/crico/cli/infrastructure/transport"
)

func DefaultAdapters() cli.Adapters {
	return cli.Adapters{Journal: journal.Store{}, Config: config.Reader{}, RPC: transport.Client{}}
}
func NewEngine() cli.Engine { return cli.Engine{Adapters: DefaultAdapters()} }
