package routerssh

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
	"infradesktop/internal/modules/pulse"
)

func (s *liveSession) readHealth(ctx context.Context) *equipment.DeviceHealth {
	out, fault := s.runLive(ctx, deviceparse.ConcSummaryCommand, 8192)
	if fault != pulse.ReadOK {
		return nil
	}
	rows, code := deviceparse.ParseConcSummary(out)
	if code != equipment.OK || len(rows) == 0 {
		return nil
	}
	return deviceHealthFromSummaryRows(rows, time.Now().UTC())
}

func deviceHealthFromSummaryRows(rows []equipment.PPReadRow, at time.Time) *equipment.DeviceHealth {
	h := &equipment.DeviceHealth{At: equipment.PPTime(at)}
	for _, r := range rows {
		if r.Conc == nil {
			continue
		}
		if r.Kind == "summary" || r.Name == "summary" {
			h.CPU = parseUintStr(r.Conc.Fields["cpu"])
			h.FreeMemory = parseUintStr(r.Conc.Fields["free-memory"])
			h.TotalMemory = parseUintStr(r.Conc.Fields["total-memory"])
		}
		if r.Kind == "health-v7" || r.Name == "health-v7" {
			switch r.Conc.Fields["name"] {
			case "temperature":
				h.Temperature = parseFloatStr(r.Conc.Fields["value"])
			case "voltage":
				h.Voltage = parseFloatStr(r.Conc.Fields["value"])
			}
		}
	}
	return h
}

func (s *liveSession) readInterfaces(ctx context.Context) []pulse.InterfaceCounter {
	out, fault := s.runLive(ctx, pppoeparse.PPHealthFirstCommand, 65536)
	if fault != pulse.ReadOK {
		return nil
	}
	snap, code := pppoeparse.ParsePPHealth(out)
	if code != equipment.OK || len(snap.Interfaces) == 0 {
		return nil
	}
	counters := make([]pulse.InterfaceCounter, 0, len(snap.Interfaces))
	for _, it := range snap.Interfaces {
		linkUp := interfaceLastLinkUp(it.Sample.ID)
		counters = append(counters, pulse.InterfaceCounter{
			Name:       it.Row.Name,
			Kind:       it.Kind,
			Running:    it.Row.Running,
			Disabled:   it.Row.Disabled,
			RxBytes:    it.Sample.RX,
			TxBytes:    it.Sample.TX,
			RxErrors:   parseUintPtr(it.Row.RXErrors),
			TxErrors:   parseUintPtr(it.Row.TXErrors),
			LastLinkUp: linkUp,
		})
	}
	return counters
}

func interfaceLastLinkUp(id string) string {
	parts := strings.Split(id, "\x00")
	if len(parts) >= 3 {
		return parts[2]
	}
	return ""
}

func (s *liveSession) ReadAPRegistration(ctx context.Context) (*equipment.RadioReading, equipment.Code) {
	reading, code, _ := s.readAPRegistration(ctx) // ignored: demand already has a start timestamp.
	return reading, code
}

func (s *liveSession) readAPRegistration(ctx context.Context) (*equipment.RadioReading, equipment.Code, time.Time) {
	s.registrationMu.Lock()
	defer s.registrationMu.Unlock()
	started := time.Now()
	out, fault := s.runLive(ctx, radioparse.RadioRegistrationCommand, equipment.PPWireBytes)
	if fault != pulse.ReadOK {
		return nil, equipment.APRegistrationUnreachable, started
	}
	reg, code := radioparse.ParseRadioRegistration(out)
	if code == equipment.APRegistrationStationMode {
		return nil, code, started
	}
	if code != equipment.OK || !equipment.IsAPRegistration(reg) {
		return nil, equipment.APRegistrationFailed, started
	}
	reg.At, reg.Compatible = equipment.PPTime(time.Now()), true
	return reg, equipment.OK, started
}

func (s *liveSession) readAPRadio(ctx context.Context, reading *pulse.Reading) {
	reg, code, started := s.readAPRegistration(ctx)
	reading.APRegistration, reading.APRegistrationCode, reading.APRegistrationStart = reg, code, started
	if code != equipment.OK {
		return
	}
	// Prefer noise-floor from RadioAPCommand on the same round; signal - snr is fallback only.
	var noiseFloor *float64
	if apOut, apFault := s.runLive(ctx, radioparse.RadioAPCommand, equipment.PPWireBytes); apFault == pulse.ReadOK {
		if apRead, apCode := radioparse.ParseRadioAP(apOut); apCode == equipment.OK && apRead != nil {
			noiseFloor = extractAPNoiseFloor(apRead)
		}
	}
	reading.APRadio = buildAPRadioReading(reg, noiseFloor)
}

func extractAPNoiseFloor(r *equipment.RadioReading) *float64 {
	for _, iface := range r.Interfaces {
		for _, m := range iface.Metrics {
			if m.Name == "noise" {
				v := m.Value
				return &v
			}
		}
	}
	return nil
}

type apRadioAcc struct {
	sigSum, noiseSum, ccqSum, modSum float64
	sigN, noiseN, ccqN, modN         int
}

func extractAPClientMetrics(c equipment.RadioClient, noiseFloor *float64, acc *apRadioAcc) pulse.APRadioClientReading {
	cr := pulse.APRadioClientReading{Interface: c.Interface, MAC: c.MAC}
	var sigVal, snrVal *float64
	for _, m := range c.Metrics {
		switch m.Name {
		case "signal":
			v := m.Value
			sigVal = &v
			acc.sigSum += v
			acc.sigN++
			x10 := int64(math.Round(v * 10))
			cr.SignalX10 = &x10
		case "snr":
			v := m.Value
			snrVal = &v
		case "ccq", "ccq_tx":
			if cr.CCQX10 == nil {
				acc.ccqSum += m.Value
				acc.ccqN++
				x10 := int64(math.Round(m.Value * 10))
				cr.CCQX10 = &x10
			}
		case equipment.RadioMetricRateTx:
			kbps := int64(math.Round(m.Value * 1000))
			cr.TxModKbps = &kbps
			acc.modSum += m.Value
			acc.modN++
		case equipment.RadioMetricRateRx:
			kbps := int64(math.Round(m.Value * 1000))
			cr.RxModKbps = &kbps

		}
	}
	if noiseFloor == nil && sigVal != nil && snrVal != nil {
		acc.noiseSum += (*sigVal - *snrVal)
		acc.noiseN++
	}
	return cr
}

func buildAPRadioReading(reg *equipment.RadioReading, noiseFloor *float64) *pulse.APRadioReading {
	out := &pulse.APRadioReading{
		Clients:   len(reg.Clients),
		APClients: make([]pulse.APRadioClientReading, 0, len(reg.Clients)),
	}
	var acc apRadioAcc
	for _, c := range reg.Clients {
		out.APClients = append(out.APClients, extractAPClientMetrics(c, noiseFloor, &acc))
	}
	if acc.sigN > 0 {
		v := int64(math.Round((acc.sigSum / float64(acc.sigN)) * 10))
		out.SigX10 = &v
	}
	if noiseFloor != nil {
		v := int64(math.Round(*noiseFloor * 10))
		out.NoiseX10 = &v
	} else if acc.noiseN > 0 {
		v := int64(math.Round((acc.noiseSum / float64(acc.noiseN)) * 10))
		out.NoiseX10 = &v
	}
	if acc.ccqN > 0 {
		v := int64(math.Round((acc.ccqSum / float64(acc.ccqN)) * 10))
		out.CCQX10 = &v
	}
	if acc.modN > 0 {
		capKbps := int64(math.Round((acc.modSum / float64(acc.modN)) * monitoring.DefaultChannelEfficiency * 1000))
		out.CapKbps = &capKbps
	}
	return out
}

func parseUintStr(s string) *uint64 {
	if s == "" {
		return nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func parseUintPtr(s *string) *uint64 {
	if s == nil {
		return nil
	}
	return parseUintStr(*s)
}

func parseFloatStr(s string) *float64 {
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}
