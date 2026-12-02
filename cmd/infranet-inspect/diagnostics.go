package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func validateDiagnosticOptions(opts cliOptions) bool {
	cmd := opts.args[0]
	if opts.raw && (alwaysSanitized(cmd) || opts.network) {
		fmt.Fprintln(opts.stderr, "Este comando sempre anonimiza a saída")
		return false
	}
	if opts.golden && cmd == "probe" && opts.jsonOut {
		fmt.Fprintln(opts.stderr, "Escolha --golden para texto do parser ou --json para métricas e texto")
		return false
	}
	if opts.network && cmd != "events" || opts.smokeOutput != "" && cmd != "smoke" && cmd != "atlas-preview" {
		fmt.Fprintln(opts.stderr, "Use --network com events e --output com smoke ou atlas-preview")
		return false
	}
	return true
}

func runDiagnosticCmd(ctx context.Context, client *ipc.InspectClient, cmd string, args []string, opts cliOptions) int {
	switch cmd {
	case "exec":
		return runExecCmd(ctx, client, args, opts)
	case "probe":
		return runProbeCmd(ctx, client, args, opts)
	case string(equipment.TransportSSH), "view":
		return runDeviceDiagnosticCmd(ctx, client, cmd, args, opts)
	case "smoke":
		return runSmokeCmd(ctx, client, args, opts)
	case "atlas-preview":
		return runAtlasPreviewCmd(ctx, client, args, opts)
	default:
		fmt.Fprintf(opts.stderr, "unknown command: %s\n", cmd)
		return 2
	}
}

func runDeviceDiagnosticCmd(ctx context.Context, client *ipc.InspectClient, cmd string, args []string, opts cliOptions) int {
	if len(args) != 1 {
		fmt.Fprintf(opts.stderr, "usage: infranet-inspect %s <equipamento>\n", cmd)
		return 2
	}
	var body any
	var code foundation.Code
	switch cmd {
	case string(equipment.TransportSSH):
		body, code = client.SSH(ctx, args[0])
	case "view":
		body, code = client.View(ctx, args[0])
	}
	if code != foundation.OK {
		return printError(opts, code, cmd+" failed")
	}
	return writeJSON(opts.stdout, body)
}

func runProbeCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) != 2 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect probe <equipamento> <sonda> [--json|--golden]")
		return 2
	}
	report, code := client.Probe(ctx, args[0], args[1])
	if len(report.Available) > 0 {
		if opts.jsonOut {
			return writeProbeJSON(opts, report, 2)
		}
		fmt.Fprintln(opts.stderr, "Sonda desconhecida. Disponíveis:", strings.Join(report.Available, ", "))
		return 2
	}
	if code != foundation.OK || report.ProbeResult == nil {
		return printError(opts, code, "probe failed")
	}
	if opts.golden {
		return writeProbeGolden(opts, report)
	}
	exit := 0
	if foundation.Code(report.Code) != foundation.OK {
		exit = 1
	}
	if opts.jsonOut {
		return writeProbeJSON(opts, report, exit)
	}
	first := "-"
	if report.FirstByteMS != nil {
		first = fmt.Sprint(*report.FirstByteMS)
	}
	// ignored: command output needs the write error, not the byte count.
	if _, err := fmt.Fprintf(opts.stdout, "code=%s total_ms=%d command_ms=%d first_byte_ms=%s bytes=%d reason=%s\n%s",
		report.Code, report.TotalMS, report.CommandMS, first, report.Bytes, emptyDash(report.Reason), report.Text); err != nil {
		return 1
	}
	return exit
}

func writeProbeJSON(opts cliOptions, report ipc.InspectProbeReport, exit int) int {
	if writeJSON(opts.stdout, report) != 0 {
		return 1
	}
	return exit
}

func writeProbeGolden(opts cliOptions, report ipc.InspectProbeReport) int {
	if foundation.Code(report.Code) != foundation.OK || report.Text == "" {
		return printError(opts, foundation.Code(report.Code), "probe golden unavailable")
	}
	// ignored: the caller only needs the write error.
	if _, err := io.WriteString(opts.stdout, report.Text); err != nil {
		return 1
	}
	return 0
}

func inspectEvents(ctx context.Context, client *ipc.InspectClient, args []string, since time.Duration,
	opts cliOptions,
) ([]ipc.InspectEvent, foundation.Code) {
	if !opts.network {
		return client.Events(ctx, args[0], since, opts.kindFilter, opts.raw)
	}
	target := ""
	if len(args) != 0 {
		target = args[0]
	}
	return client.NetworkEvents(ctx, target, since, opts.kindFilter)
}

func alwaysSanitized(cmd string) bool {
	switch cmd {
	case "exec", "probe", string(equipment.TransportSSH), "view", "smoke", "atlas-preview":
		return true
	default:
		return false
	}
}
