package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

const regressionFile = "REGRESSAO-REAL.md"
const installedRegression = "/usr/share/doc/infradesktop/" + regressionFile

type smokeCase struct {
	Journey string `json:"journey"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
}

type smokeReport struct {
	Since            string      `json:"since"`
	ObservedAt       string      `json:"observed_at"`
	EvidenceSource   string      `json:"evidence_source,omitempty"`
	CaptureStartedAt string      `json:"capture_started_at,omitempty"`
	CaptureExpiresAt string      `json:"capture_expires_at,omitempty"`
	UIErrors         *int        `json:"ui_errors"`
	WindowObserved   bool        `json:"window_observed"`
	JournalReadable  bool        `json:"journal_readable"`
	Cases            []smokeCase `json:"cases"`
}

type smokeEvidence struct {
	uiErrors      int
	uiEntries     int
	registrations int
}

func runSmokeCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) != 0 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect smoke [--since <timestamp RFC3339|duração>] [--output caminho] [--json]")
		return 2
	}
	report, err := collectSmoke(ctx, client, opts.since)
	if err != nil {
		fmt.Fprintln(opts.stderr, err)
		return 1
	}
	if opts.relayEvidence != "" {
		if err := applyRelayEvidence(&report, opts.relayEvidence); err != nil {
			fmt.Fprintln(opts.stderr, err)
			return 1
		}
	}
	if err = outputSmoke(opts, report); err != nil {
		fmt.Fprintln(opts.stderr, err)
		return 1
	}
	for _, test := range report.Cases {
		if test.Status == "FAIL" || test.Status == "FALHOU" {
			return 1
		}
	}
	return 0
}

func collectSmoke(ctx context.Context, client *ipc.InspectClient, sinceArg string) (smokeReport, error) {
	now := time.Now()
	since, err := smokeSince(ctx, client, now, sinceArg)
	if err != nil {
		return smokeReport{}, err
	}
	if client.UsesCollector() {
		return collectCollectorSmoke(ctx, client, since, now)
	}
	source, err := openRegression()
	if err != nil {
		return smokeReport{}, err
	}
	defer source.Close()
	uid := fmt.Sprintf("_UID=%d", os.Getuid())
	ui, uiErr := smokeJournal(ctx, since, now, uid, "_EXE=/usr/bin/infradesktop")
	daemon, daemonErr := smokeJournal(ctx, since, now, uid, "_COMM=infradesktopd")
	evidence := smokeEvidence{uiEntries: len(ui)}
	report := smokeReport{
		Since: since.Format(time.RFC3339Nano), ObservedAt: now.Format(time.RFC3339Nano),
		JournalReadable: uiErr == nil, WindowObserved: len(ui) != 0,
	}
	if uiErr == nil {
		evidence.uiErrors = countSmokePrefix(ui, "ui error ")
		report.UIErrors = &evidence.uiErrors
	}
	if daemonErr == nil {
		evidence.registrations = countRegistrationSuccess(daemon)
	}
	report.Cases, err = evaluateRegression(bufio.NewScanner(source), evidence)
	return report, err
}

func smokeSince(ctx context.Context, client *ipc.InspectClient, now time.Time, raw string) (time.Time, error) {
	if raw != "" {
		if at, err := time.Parse(time.RFC3339Nano, raw); err == nil && !at.After(now) {
			return at, nil
		}
		if age, err := parseSinceDuration(raw); err == nil && age > 0 {
			return now.Add(-age), nil
		}
		return time.Time{}, fmt.Errorf("janela do smoke inválida")
	}
	if pkg, err := os.Stat("/var/lib/dpkg/info/infradesktop.list"); err == nil && !pkg.ModTime().After(now) {
		return pkg.ModTime(), nil
	}
	status, code := client.Status(ctx)
	if code != foundation.OK {
		return time.Time{}, fmt.Errorf("início do pacote indisponível (%s). Informe --since", code)
	}
	return now.Add(-time.Duration(status.HeartbeatSeconds+1) * time.Second), nil
}

func openRegression() (*os.File, error) {
	// Inside the checkout use the original table. The package carries a copy
	// for operators who run the inspector outside the repository.
	for _, path := range []string{filepath.Join("docs", "evidence", regressionFile), installedRegression} {
		f, err := os.Open(path)
		if err == nil {
			return f, nil
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%s indisponível", regressionFile)
}

func smokeJournal(ctx context.Context, start, end time.Time, scope ...string) ([]string, error) {
	args := []string{"--no-pager", "--quiet", "--output=json",
		"--since=@" + strconv.FormatInt(start.Unix(), 10), "--until=@" + strconv.FormatInt(end.Unix(), 10)}
	out, err := exec.CommandContext(ctx, "journalctl", append(args, scope...)...).Output()
	if err != nil {
		return nil, err
	}
	var messages []string
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var entry struct {
			Message string `json:"MESSAGE"`
		}
		if json.Unmarshal(scanner.Bytes(), &entry) == nil {
			messages = append(messages, entry.Message)
		}
	}
	return messages, scanner.Err()
}

func countSmokePrefix(messages []string, prefix string) int {
	count := 0
	for _, msg := range messages {
		if strings.HasPrefix(msg, prefix) {
			count++
		}
	}
	return count
}

func countRegistrationSuccess(messages []string) int {
	count := 0
	for _, msg := range messages {
		if strings.Contains(msg, "routerssh radio event=registration_read ") && strings.HasSuffix(msg, " code=OK") {
			count++
		}
	}
	return count
}

func evaluateRegression(table *bufio.Scanner, evidence smokeEvidence) ([]smokeCase, error) {
	var cases []smokeCase
	inTable := false
	for table.Scan() {
		line := strings.TrimSpace(table.Text())
		if strings.HasPrefix(line, "| Jornada | Como conferir |") {
			inTable = true
			continue
		}
		if !inTable || strings.HasPrefix(line, "| ---") {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		fields := strings.Split(line, "|")
		if len(fields) < 5 {
			return nil, fmt.Errorf("linha inválida no roteiro de regressão")
		}
		cases = append(cases, smokeJourney(strings.TrimSpace(fields[1]), fields[2], evidence))
	}
	if err := table.Err(); err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("roteiro de regressão sem jornadas")
	}
	return cases, nil
}

func smokeJourney(name, instructions string, evidence smokeEvidence) smokeCase {
	result := smokeCase{Journey: name, Status: "MANUAL", Reason: strings.TrimSpace(instructions)}
	switch {
	case strings.Contains(instructions, "<!-- smoke:ui-count -->"):
		result.Reason = "O journal ainda não registrou atividade da janela."
		if evidence.uiEntries > 0 {
			result.Status = "PASS"
			result.Reason = "Janela observada no journal, com zero linhas ui error."
		}
		if evidence.uiErrors > 0 {
			result.Status = "FAIL"
			result.Reason = fmt.Sprintf("%d linhas ui error desde o início do pacote", evidence.uiErrors)
		}
	case strings.Contains(instructions, "<!-- smoke:ui-errors -->"):
		result.Reason = "Abra a ficha vinculada com o gráfico por dois minutos. O journal não registrou atividade da janela."
		if evidence.uiEntries != 0 {
			result.Reason = "Journal da janela com zero linhas ui error. Confirme dois minutos de gráfico visível na ficha vinculada."
		}
		if evidence.uiErrors != 0 {
			result.Status = "FAIL"
			result.Reason = fmt.Sprintf("%d linhas ui error desde o início do pacote", evidence.uiErrors)
		}
	case strings.Contains(instructions, "<!-- smoke:registration -->"):
		result.Reason = fmt.Sprintf("%d leituras Registration com OK no journal. Confirme a cadência, o filtro e a tabela na aba.",
			evidence.registrations)
	case strings.Contains(instructions, "<!-- smoke:window-errors -->"):
		result.Reason = fmt.Sprintf("%d linhas ui error na janela do smoke. Confirme a reconexão da sessão e o vínculo na mesma ficha.",
			evidence.uiErrors)
	}
	return result
}

func outputSmoke(opts cliOptions, report smokeReport) error {
	if opts.smokeOutput != "-" {
		path := opts.smokeOutput
		if path == "" {
			path = "smoke.json"
		}
		if err := saveSmoke(path, report); err != nil {
			return err
		}
	}
	if opts.jsonOut || opts.smokeOutput == "-" {
		enc := json.NewEncoder(opts.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	for _, test := range report.Cases {
		// ignored: the caller needs the write error only.
		if _, err := fmt.Fprintf(opts.stdout, "%s\t%s\t%s\n", test.Status, test.Journey, test.Reason); err != nil {
			return err
		}
	}
	return nil
}

func saveSmoke(path string, report smokeReport) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".smoke-*")
	if err != nil {
		return err
	}
	// ignored: the temporary file is already gone after a successful rename.
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err = enc.Encode(report); err != nil {
		// ignored: a serialization error is the primary failure.
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
