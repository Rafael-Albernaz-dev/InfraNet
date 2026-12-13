package main

import (
	"context"
	"fmt"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

func runDBStatsCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) != 0 || opts.raw {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect db-stats [--json|--local]")
		return 2
	}
	stats, code := client.DBStats(ctx)
	if code != foundation.OK {
		return printError(opts, code, "db-stats failed")
	}
	return writeJSON(opts.stdout, stats)
}
