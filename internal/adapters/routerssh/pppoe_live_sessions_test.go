package routerssh_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/testsupport/sshfixture"
)

func TestLiveReadSamplesOver400SessionsWithOneCommandPerRound(t *testing.T) {
	const total = 420
	var bandRounds atomic.Int32
	expectedCmd, _ := pppoeparse.BuildPPFastBandCommand(nil)
	peer := startManySessionsPeer(t, total, expectedCmd, &bandRounds)
	defer peer.Close()

	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-420", Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()}
	live, fault := routerssh.OpenLiveWithRegistry(context.Background(), reg, d, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer live.Close()
	if _, fault = live.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator}); fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	commandsAfterSeed := peer.Commands.Load()

	target := buildManySessionsTarget(total)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	published := make(chan *equipment.PPReadResult, 4)
	done := make(chan equipment.Code, 1)
	go func() {
		_, c := (routerssh.Adapter{Registry: reg}).ReadPP(ctx, equipment.PPReadRequest{
			Device: d, User: "reader", Secret: sshfixture.Password, Scope: string(equipment.RadioLive),
			Target: target, Check: func() equipment.Code { return equipment.OK },
			Publish: func(r *equipment.PPReadResult) equipment.Code {
				published <- r
				return equipment.OK
			},
		})
		done <- c
	}()

	var first *equipment.PPReadResult
	select {
	case first = <-published:
	case <-time.After(2 * time.Second):
		t.Fatal("first sample for 420 sessions did not arrive within 2s")
	}
	cancel()
	<-done
	if got := peer.Commands.Load() - commandsAfterSeed; got != 1 {
		t.Fatalf("expected 1 command for first published sample after live seed, got %d", got)
	}
	if len(first.Rows) != total {
		t.Fatalf("expected %d rows, got %d", total, len(first.Rows))
	}
	for i, row := range first.Rows {
		if row.Download == nil || row.Upload == nil {
			t.Fatalf("row %d missing instant rate: %+v", i, row)
		}
	}
}

func startManySessionsPeer(
	t *testing.T, total int, expectedBandCmd string, bandRounds *atomic.Int32,
) *sshfixture.Server {
	t.Helper()
	peer, err := sshfixture.Start(sshfixture.Config{Command: func(command string) (string, bool) {
		if strings.Contains(command, `name="<pppoe-`) {
			t.Error("live meter used a per-page filter")
		}
		switch {
		case strings.Contains(command, "/log find"):
			return "C\t=2026-11-19\t=12:00:00\t=-10800\nZ\t0\t*0\tfalse\n", true
		case strings.Contains(command, `:put ("L\t1\t"`):
			return fmt.Sprintf("L\t1\t1d0h0m0s\t5\t%d\tCCR\r\n", total), true
		case command == pppoeparse.PPPoECommand:
			return buildManySessionsPPPoETranscript(total), true
		case command == pppoeparse.PulseCountersCommand:
			return buildManySessionsPulseCounters(total), true
		case command == pppoeparse.PPContextCommand:
			return "C\t1\t7.14.3\t1d0h0m0s\nZ\t0\tcomplete\t1d0h0m0s\n", true
		case command == expectedBandCmd:
			r := bandRounds.Add(1)
			return buildManySessionsBandTranscript(total, uint64(r)), true
		default:
			return "", false
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	return peer
}

func buildManySessionsTarget(total int) *equipment.PPReadTarget {
	now := time.Now()
	up := equipment.PPInterval{Known: true, Min: int64(24 * time.Hour), Max: int64(24*time.Hour + time.Second)}
	sessUp := equipment.PPInterval{Known: true, Min: int64(time.Hour), Max: int64(time.Hour + time.Second)}
	rows := make([]equipment.PPRow, total)
	for i := 0; i < total; i++ {
		rows[i] = equipment.PPRow{
			ID: fmt.Sprintf("row-%d", i), RemoteID: fmt.Sprintf("*%d", i+1), SessionID: fmt.Sprintf("s-%d", i+1),
			Login: fmt.Sprintf("lab-%03d", i), Address: fmt.Sprintf("198.51.%d.%d", 100+i/200, 1+i%200),
			Caller: "02:00:00:00:00:01", Uptime: sessUp,
		}
	}
	return &equipment.PPReadTarget{
		Observation: equipment.PPObservation{Provenance: equipment.PPProvenance{Version: "7.14.3", RouterUptime: up}},
		Rows:        rows, Prepared: now,
		Age: equipment.PPInterval{Known: true, Min: 0, Max: int64(time.Second)},
	}
}

func buildManySessionsPPPoETranscript(total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "H\t1\t%d\t7.14.3\t1d0h0m0s\n", total)
	for i := 0; i < total; i++ {
		fmt.Fprintf(&b, "R\t*%d\ts-%d\tlab-%03d\t198.51.%d.%d\t02:00:00:00:00:01\t1h0s\n",
			i+1, i+1, i, 100+i/200, 1+i%200)
	}
	fmt.Fprintf(&b, "Z\t%d\tcomplete\t1d0h0m0s\n", total)
	return b.String()
}

func buildManySessionsPulseCounters(total int) string {
	var b strings.Builder
	for i := 0; i < total; i++ {
		fmt.Fprintf(&b, "C\t<pppoe-lab-%03d>\t%d\t%d\t1492\n", i, 1000+i, 2000+i)
	}
	fmt.Fprintf(&b, "Z\t%d\n", total)
	return b.String()
}

func buildManySessionsBandTranscript(total int, mult uint64) string {
	var b strings.Builder
	b.WriteString("B\t1\t7.14.3\t1d0h0m0s\t8\n")
	for i := 0; i < total; i++ {
		rx := uint64(1000+i) + mult*10000
		tx := uint64(2000+i) + mult*20000
		fmt.Fprintf(&b, "C\t<pppoe-lab-%03d>\t%d\t%d\n", i, rx, tx)
	}
	for i := 0; i < total; i++ {
		fmt.Fprintf(&b, "S\t*%d\tlab-%03d\t02:00:00:00:00:01\t198.51.%d.%d\t1h0s\n",
			i+1, i, 100+i/200, 1+i%200)
	}
	fmt.Fprintf(&b, "Z\t%d\tcomplete\t1d0h0m0s\n", total)
	return b.String()
}

func TestPPPoEContextReadsMTUAndEncodingAndLeavesZeroQueueUnset(t *testing.T) {
	if !strings.Contains(pppoeparse.PPContextCommand, "name=$ppContextName") ||
		!strings.Contains(pppoeparse.PPContextCommand, "actual-mtu") ||
		!strings.Contains(pppoeparse.PPPoECommand, `"encoding"`) {
		t.Fatal("missing queue name lookup, actual-mtu or encoding in commands")
	}
	contextBody := "C\t1\t7.14.3\t2d1h1s\n" +
		"T\t*A\t<pppoe-synthetic>\tsynthetic\t02:00:00:00:00:01\t198.51.100.1\t1h1s\t" +
		"PPPoE-Fibra\tvlan100\t100\t?\t?\t\t0/0\t\tunavailable\tnone\t\t1492\n" +
		"Z\t1\tcomplete\t2d1h1s\n"
	peer, err := sshfixture.Start(sshfixture.Config{
		PPPoE: func() string {
			return "H\t1\t1\t7.14.3\t2d1h1s\nR\t*1\tsid\tsynthetic\t198.51.100.1\t" +
				"02:00:00:00:00:01\t1h1s\tMPPE128 stateless\nZ\t1\tcomplete\t2d1h1s\n"
		},
		Command: func(command string) (string, bool) { return contextBody, command == pppoeparse.PPContextCommand },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	dev := equipment.Device{Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()}
	o, code := (routerssh.Adapter{}).CollectPPPoE(
		context.Background(), dev, "reader", sshfixture.Password, func() equipment.Code { return equipment.OK },
	)
	if code != equipment.OK || o == nil || len(o.Rows) != 1 {
		t.Fatal("collect failed", code)
	}
	assertEnrichedRouterFields(t, o.Rows[0])
}

func assertEnrichedRouterFields(t *testing.T, r equipment.PPRow) {
	t.Helper()
	if r.Encoding != "MPPE128 stateless" || r.MTU == nil || *r.MTU != 1492 || r.Caller != "02:00:00:00:00:01" {
		t.Fatalf("unexpected row fields: %+v", r)
	}
	if r.Context == nil || r.Context.Service != "PPPoE-Fibra" || r.Context.Interface != "vlan100" ||
		r.Context.DownloadLimit != "" || r.Context.UploadLimit != "" {
		t.Fatalf("unexpected context fields: %+v", r.Context)
	}
}
