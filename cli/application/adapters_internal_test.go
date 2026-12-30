package cli

import (
	"github.com/Zubrium/crico/cli/infrastructure/config"
	journalstore "github.com/Zubrium/crico/cli/infrastructure/journal"
	"github.com/Zubrium/crico/cli/infrastructure/transport"
)

func testAdapters() Adapters {
	return Adapters{Journal: journalstore.Store{}, Config: config.Reader{}, RPC: transport.Client{}}
}
