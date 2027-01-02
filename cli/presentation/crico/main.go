package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"

	"github.com/Zubrium/crico/cli/presentation/corecommand"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		v := version
		if v == "dev" {
			if info, ok := debug.ReadBuildInfo(); ok && strings.HasPrefix(info.Main.Version, "v") {
				v = strings.TrimPrefix(info.Main.Version, "v")
			}
		}
		fmt.Println("crico version " + v)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := corecommand.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
