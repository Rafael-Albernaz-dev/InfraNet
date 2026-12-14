package main

import (
	"context"
	"encoding/json"
	"fmt"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
	"io"
	"sort"
	"strconv"
	"strings"
)

func runDevicesCmd(ctx context.Context, client *ipc.InspectClient, opts cliOptions) int {
	devs, code := client.Devices(ctx, opts.roleFilter, opts.groupFilter, opts.raw)
	if code != foundation.OK {
		return printError(opts, code, "devices failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, devs)
	}
	for _, d := range devs {
		fmt.Fprintf(opts.stdout, "%s\t%s\t%s\trole=%s\tstate=%s\tsince=%s\tlast_read=%s\tlast_error=%s\n",
			d.ID, d.Name, d.Address, d.Role, d.State, emptyDash(d.Since),
			emptyDash(d.LastReadAt), formatDeviceError(d.LastError, d.LastErrorReason))
	}
	return 0
}

func runDeviceCmd(
	ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions,
) int {
	if len(args) != 1 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect device <nome|IP|id>")
		return 2
	}
	detail, code := client.Device(ctx, args[0], opts.raw)
	if code != foundation.OK {
		return printError(opts, code, "device failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, detail)
	}
	fmt.Fprintf(opts.stdout, "id=%s name=%s ip=%s role=%s group=%s state=%s since=%s last_read=%s last_error=%s\n",
		detail.ID, detail.Name, detail.Address, detail.Role, emptyDash(detail.Group),
		detail.State, emptyDash(detail.Since), emptyDash(detail.LastReadAt),
		formatDeviceError(detail.LastError, detail.LastErrorReason))
	fmt.Fprintf(opts.stdout, "model=%s version=%s uptime=%s counts=%s\n",
		emptyDash(detail.Model), emptyDash(detail.Version), emptyDash(detail.Uptime),
		formatCountsMap(detail.Counts))
	if p := detail.PulsePolicy; p != nil {
		fmt.Fprintf(opts.stdout, "ping_seconds=%d losses_to_offline=%d read_seconds=%d\n", p.PingSeconds, p.LossesToOffline, p.ReadSeconds)
	}
	if opts.raw && len(detail.RawSessions) > 0 {
		fmt.Fprintf(opts.stdout, "raw_sessions=%s\n", strings.Join(detail.RawSessions, ", "))
	} else if opts.raw && len(detail.RawClients) > 0 {
		fmt.Fprintf(opts.stdout, "raw_clients=%s\n", strings.Join(detail.RawClients, ", "))
	} else if len(detail.MaskedClients) > 0 {
		fmt.Fprintf(opts.stdout, "clients=%s\n", strings.Join(detail.MaskedClients, ", "))
	}
	return 0
}

func runConnsCmd(ctx context.Context, client *ipc.InspectClient, opts cliOptions) int {
	conns, code := client.Conns(ctx, opts.raw)
	if code != foundation.OK {
		return printError(opts, code, "conns failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, conns)
	}
	for _, c := range conns {
		sample := "-"
		if c.FirstSample != nil {
			sample = fmt.Sprintf("%s:%s:%dms", c.FirstSample.Scope, c.FirstSample.Source, c.FirstSample.ElapsedMS)
		}
		fmt.Fprintf(opts.stdout, "%s\tname=%s\tip=%s\topen=%t\topened_at=%s\tactive_channels=%d\treopens=%d\treason=%s\tfirst_sample=%s\n",
			c.DeviceID, emptyDash(c.DeviceName), emptyDash(c.Address), c.Open, emptyDash(c.OpenedAt),
			c.ActiveChannels, c.Reopens, emptyDash(c.ReopenReason), sample)
	}
	return 0
}

func runEventsCmd(
	ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions,
) int {
	if len(args) > 1 || (len(args) == 0 && !opts.network) {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect events [equipamento] [--network] [--since 24h] [--kind <kind>]")
		return 2
	}
	since, err := parseSinceDuration(opts.since)
	if err != nil {
		fmt.Fprintln(opts.stderr, err.Error())
		return 2
	}
	events, code := inspectEvents(ctx, client, args, since, opts)
	if code != foundation.OK {
		return printError(opts, code, "events failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, events)
	}
	for _, e := range events {
		fmt.Fprintf(opts.stdout, "%s\tkind=%s\tdevice=%s\tended_at=%s\tclient=%s\tcount=%d\treason=%s\n",
			e.At, e.Kind, emptyDash(e.DeviceID), emptyDash(e.EndedAt), emptyDash(e.Login), e.Count, emptyDash(e.Reason))
	}
	return 0
}

func runLogCmd(
	ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions,
) int {
	if len(args) != 1 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect log <equipamento> [--category c] [--problems] [--since 24h] [--json]")
		return 2
	}
	since, err := parseSinceDuration(opts.since)
	if err != nil {
		fmt.Fprintln(opts.stderr, err.Error())
		return 2
	}
	rows, code := client.Log(ctx, args[0], since, opts.categoryFilter, opts.problemsOnly)
	if code != foundation.OK {
		return printError(opts, code, "log failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, rows)
	}
	for _, row := range rows {
		fmt.Fprintf(opts.stdout, "%s\tcat=%s\tsev=%s\trepeat=%d\tevent=%s\tmsg=%s\n",
			row.LastAt, row.Category, row.Severity, max(1, row.Repeat), emptyDash(row.Event), row.Message)
	}
	return 0
}

func runReadCmd(
	ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions,
) int {
	if len(args) != 2 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect read <equipamento> <sessions|ppp-catalog|radio|health|config|monitoring|ppp-context>")
		return 2
	}
	if opts.golden {
		return runReadGoldenCmd(ctx, client.ReadRadioGolden, args, opts)
	}
	report, code := client.Read(ctx, args[0], args[1], opts.raw)
	if code != foundation.OK {
		return printError(opts, code, "read failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, report)
	}
	fmt.Fprintf(opts.stdout, "device=%s (%s) scope=%s code=%s reason=%s stages=%s counts=%s\n",
		report.DeviceName, report.Address, report.Scope, report.Code,
		emptyDash(report.Reason), formatStagesList(report.Stages), formatCountsMap(report.Counts))
	if len(report.Items) > 0 {
		fmt.Fprintf(opts.stdout, "items=%s\n", strings.Join(report.Items, ", "))
	}
	for _, s := range report.Series {
		fmt.Fprintf(opts.stdout, "series=%s code=%s supported=%t window=%s points=%d now=%s avg=%s p95=%s max=%s gaps=%d%s\n",
			s.Kind, s.Code, s.Supported, s.Window, s.Points, formatSeriesValue(s.Now), formatSeriesValue(s.Avg),
			formatSeriesValue(s.P95), formatSeriesValue(s.Max), s.Gaps, formatSeriesReason(s.UnsupportedReason))
	}
	return 0
}

func formatSeriesValue(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 1, 64)
}

func formatSeriesReason(reason string) string {
	if reason == "" {
		return ""
	}
	return " reason=" + strconv.Quote(reason)
}

func runReadGoldenCmd(
	ctx context.Context, readGolden func(context.Context, string) (*ipc.InspectGoldenReport, foundation.Code),
	args []string, opts cliOptions,
) int {
	canonical, ok := ipc.NormalizeInspectReadScope(args[1])
	if !ok || canonical != "radio" {
		fmt.Fprintln(opts.stderr, "--golden is only supported with 'read <AP> radio'")
		return 2
	}
	report, code := readGolden(ctx, args[0])
	if code != foundation.OK {
		return printError(opts, code, "read failed")
	}
	if !report.Captured {
		fmt.Fprintf(opts.stderr, "read failed: %s (%s)\n", report.Code, emptyDash(report.Reason))
		return 1
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, report)
	}
	if report.Code != string(foundation.OK) {
		fmt.Fprintf(opts.stderr, "# code=%s reason=%s\n", report.Code, emptyDash(report.Reason))
	}
	// ignored: stdout write failure is reported through non-zero exit if needed.
	_, _ = io.WriteString(opts.stdout, report.Golden)
	if !strings.HasSuffix(report.Golden, "\n") {
		// ignored: trailing newline write follows the golden payload write.
		_, _ = io.WriteString(opts.stdout, "\n")
	}
	return 0
}

func formatDeviceError(code, reason string) string {
	if code == "" && reason == "" {
		return "-"
	}
	if reason == "" || reason == code {
		return code
	}
	return fmt.Sprintf("%s (%s)", code, reason)
}

func formatCountsMap(counts map[string]int) string {
	if len(counts) == 0 {
		return "-"
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s:%d", k, counts[k]))
	}
	return strings.Join(parts, ",")
}

func formatStagesList(stages []ipc.InspectStage) string {
	if len(stages) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(stages))
	for _, s := range stages {
		parts = append(parts, fmt.Sprintf("%s:%dms", s.Name, s.DurationMS))
	}
	return strings.Join(parts, ",")
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func writeJSON(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

func printError(opts cliOptions, code foundation.Code, prefix string) int {
	if opts.jsonOut {
		// ignored: writeJSON exit code is superseded by returning 1 for command failure.
		_ = writeJSON(opts.stdout, map[string]any{"code": code, "error": prefix})
		return 1
	}
	if code == foundation.Unauthenticated {
		fmt.Fprintf(opts.stderr, "%s: %s (run 'infranet-inspect login')\n", prefix, code)
		return 1
	}
	fmt.Fprintf(opts.stderr, "%s: %s\n", prefix, code)
	return 1
}
