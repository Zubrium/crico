package cli_test

import (
	cli "github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
)

func testAdapters() cli.Adapters { return presentation.DefaultAdapters() }
