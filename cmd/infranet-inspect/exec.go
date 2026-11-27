package main

import (
	"context"
	"fmt"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func runExecCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) != 2 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect exec <equipamento> '<comando>' [--json]")
		return 2
	}
	report, code := client.Exec(ctx, args[0], args[1])
	if code != foundation.OK {
		return printError(opts, code, "exec failed")
	}
	if report.Code != equipment.OK {
		return writeProbeJSON(opts, report, 1)
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, report)
	}
	fmt.Fprintln(opts.stdout, report.Text)
	return 0
}
