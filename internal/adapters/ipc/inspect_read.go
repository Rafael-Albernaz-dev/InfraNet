package ipc

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"infradesktop/internal/modules/cfgbackup"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"strings"
	"time"
)

// inspectPollInterval paces job polling: fine enough for stage timings,
// coarse enough not to flood the service with status calls.
const inspectPollInterval = 100 * time.Millisecond

func inspectConfigInput(deviceID string) cfgbackup.Input {
	return cfgbackup.Input{DeviceID: deviceID}
}

func NormalizeInspectReadScope(scope string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "sessions", "sessoes", "sessões":
		return "sessions", true
	case "ppp-catalog", "catalog", "catalogo", "catálogo":
		return "ppp-catalog", true
	case "radio", "rádio":
		return "radio", true
	case "health", "saude", "saúde":
		return "health", true
	case "operations":
		return "operations", true
	case "config", "configuration", "configuracao", "configuração":
		return "config", true
	default:
		return "", false
	}
}

func (c *InspectClient) Read(
	ctx context.Context, target, scope string, raw bool,
) (*InspectReadReport, foundation.Code) {
	canonical, ok := NormalizeInspectReadScope(scope)
	if !ok {
		return nil, foundation.Invalid
	}
	retry := canonical != "config"
	// ignored: groups and error maps are not needed when resolving a device for read.
	devs, _, _, code := c.listRawDevicesWithRetry(ctx, retry)
	if code != foundation.OK {
		if !retry && code == foundation.ProfileChanged {
			return &InspectReadReport{
				Scope:  canonical,
				Code:   string(foundation.ProfileChanged),
				Reason: "empresa ativa mudou, rode de novo",
				Counts: map[string]int{},
			}, foundation.ProfileChanged
		}
		return nil, code
	}
	d, cpeOrd, found := resolveInspectTargetDevice(devs, target)
	if !found {
		return nil, foundation.Invalid
	}
	name, addr := d.Name, d.Address
	if d.CPELogin != nil && !raw {
		name = fmt.Sprintf("cliente%02d", max(1, cpeOrd))
		addr = "redacted"
	}
	report := &InspectReadReport{
		DeviceID:   d.ID,
		DeviceName: name,
		Address:    addr,
		Scope:      canonical,
		Counts:     map[string]int{},
	}
	switch canonical {
	case "sessions":
		return report, c.executeInspectSessionsRead(ctx, d, report, raw)
	case "ppp-catalog":
		return report, c.executeInspectCatalogRead(ctx, d, report)
	case "radio":
		return report, c.executeInspectRadioRead(ctx, d, report, raw)
	case "health", "operations":
		return report, c.executeInspectHealthRead(ctx, d, canonical, report)
	case "config":
		return report, c.executeInspectConfigRead(ctx, d, report)
	default:
		return nil, foundation.Invalid
	}
}

func (c *InspectClient) executeInspectSessionsRead(
	ctx context.Context, d equipment.Device, report *InspectReadReport, raw bool,
) foundation.Code {
	t0 := time.Now()
	startResp := c.authCall(ctx, Request{
		Op: "pppoe.collect-start",
		PPPoE: &equipment.PPInput{
			DeviceID: d.ID, Revision: d.Revision, Operation: uuid.NewString(),
		},
	})
	report.Stages = append(report.Stages, InspectStage{
		Name: "start", DurationMS: time.Since(t0).Milliseconds(),
	})
	if startResp.Code != foundation.OK || startResp.Data == nil ||
		startResp.Data.PPPoE == nil || startResp.Data.PPPoE.Job == nil {
		report.Code = string(startResp.Code)
		if startResp.ErrorDetail != nil {
			report.Reason = startResp.ErrorDetail.Reason
		}
		return startResp.Code
	}
	job, reason, code := c.pollPPCollectJob(ctx, startResp.Data.PPPoE.Job.ID, report)
	if code != foundation.OK {
		return code
	}
	report.Code = string(job.Code)
	report.Reason = reason
	c.populateSessionsReadSummary(ctx, d.ID, report, raw)
	return foundation.OK
}

func (c *InspectClient) pollPPCollectJob(
	ctx context.Context, jobID string, report *InspectReadReport,
) (equipment.Job, string, foundation.Code) {
	t0 := time.Now()
	deadline := time.Now().Add(equipment.QueryBudget + 2*time.Second)
	for time.Now().Before(deadline) {
		r := c.authCall(ctx, Request{
			Op: "pppoe.collect-status", PPPoE: &equipment.PPInput{JobID: jobID},
		})
		if r.Code != foundation.OK || r.Data == nil || r.Data.PPPoE == nil || r.Data.PPPoE.Job == nil {
			report.Code = string(r.Code)
			return equipment.Job{}, "", r.Code
		}
		j := *r.Data.PPPoE.Job
		if j.State != "RUNNING" {
			report.Stages = append(report.Stages, InspectStage{
				Name: "collect", DurationMS: time.Since(t0).Milliseconds(),
			})
			reason := ""
			if j.PPPoE != nil {
				reason = j.PPPoE.Quality.Reason
				report.Counts["eligible"] = j.PPPoE.Quality.Eligible
				report.Counts["returned"] = j.PPPoE.Quality.Returned
				report.Counts["wire_bytes"] = j.PPPoE.Quality.WireBytes
			}
			return j, reason, foundation.OK
		}
		time.Sleep(inspectPollInterval)
	}
	report.Code = string(foundation.Deadline)
	return equipment.Job{}, "", foundation.Deadline
}

func (c *InspectClient) populateSessionsReadSummary(
	ctx context.Context, deviceID string, report *InspectReadReport, raw bool,
) {
	t0 := time.Now()
	cur := c.authCall(ctx, Request{
		Op: "pppoe.current",
		PPPoE: &equipment.PPInput{
			DeviceID: deviceID, Query: &equipment.PPQuery{Sort: "login"},
		},
	})
	if cur.Code == foundation.OK && cur.Data != nil && cur.Data.PPPoE != nil {
		pp := cur.Data.PPPoE
		if pp.Current != nil {
			online := pp.Current.Online
			if online == 0 && pp.Current.Offline == 0 {
				online = pp.Current.Count
			}
			report.Counts["sessions_online"] = online
			report.Counts["sessions_offline"] = pp.Current.Offline
			report.Counts["sessions"] = online + pp.Current.Offline
		}
		for i, row := range pp.Rows {
			if raw {
				report.Items = append(report.Items, fmt.Sprintf("%s (%s %s)", row.Login, row.Address, row.Caller))
			} else {
				report.Items = append(report.Items, fmt.Sprintf("cliente%02d", i+1))
			}
		}
	}
	sm := c.authCall(ctx, Request{Op: "pppoe.summary", PPPoE: &equipment.PPInput{DeviceID: deviceID}})
	if sm.Code == foundation.OK && sm.Data != nil && sm.Data.PPPoE != nil && sm.Data.PPPoE.Summary != nil {
		s := sm.Data.PPPoE.Summary
		report.Counts["pppoe_servers"] = s.Servers
		report.Counts["pppoe_plans"] = s.Plans
	}
	report.Stages = append(report.Stages, InspectStage{
		Name: "summary", DurationMS: time.Since(t0).Milliseconds(),
	})
}

func (c *InspectClient) executeInspectCatalogRead(
	ctx context.Context, d equipment.Device, report *InspectReadReport,
) foundation.Code {
	code := c.runDirectPPRead(ctx, d, equipment.PPPCatalogScope, report)
	if code != foundation.OK {
		return code
	}
	t0 := time.Now()
	for _, screen := range []string{"servers", "secrets", "profiles", "l2tp"} {
		r := c.authCall(ctx, Request{
			Op: "pppoe.ppp-list",
			PPPoE: &equipment.PPInput{
				DeviceID: d.ID, PPPQuery: &equipment.PPPQuery{Screen: screen, PageSize: 25},
			},
		})
		if r.Code == foundation.OK && r.Data != nil && r.Data.PPPoE != nil {
			pp := r.Data.PPPoE
			report.Counts[screen] = pp.Total
			if screen == "secrets" {
				report.Counts["wallet"] = pp.Total
				report.Counts["blocked_secrets"] = pp.Counts["BLOCKED_SECRETS"]
				report.Counts["removed"] = pp.Counts["REMOVED"]
				// ignored: Only key presence is checked to preserve live read pool total.
				if _, hasPools := report.Counts["pools"]; !hasPools {
					report.Counts["pools"] = pp.Counts["POOLS"]
				}
			}
		}
	}
	report.Stages = append(report.Stages, InspectStage{
		Name: "catalog", DurationMS: time.Since(t0).Milliseconds(),
	})
	return foundation.OK
}

func (c *InspectClient) executeInspectHealthRead(
	ctx context.Context, d equipment.Device, scope string, report *InspectReadReport,
) foundation.Code {
	return c.runDirectPPRead(ctx, d, scope, report)
}

func (c *InspectClient) runDirectPPRead(
	ctx context.Context, d equipment.Device, scope string, report *InspectReadReport,
) foundation.Code {
	t0 := time.Now()
	startResp := c.authCall(ctx, Request{
		Op: "pppoe.read-start",
		PPPoE: &equipment.PPInput{
			DeviceID: d.ID, Revision: d.Revision, Operation: uuid.NewString(), Scope: scope,
		},
	})
	report.Stages = append(report.Stages, InspectStage{
		Name: "start", DurationMS: time.Since(t0).Milliseconds(),
	})
	if startResp.Code != foundation.OK || startResp.Data == nil ||
		startResp.Data.PPPoE == nil || startResp.Data.PPPoE.Job == nil {
		report.Code = string(startResp.Code)
		return startResp.Code
	}
	return c.pollPPReadJob(ctx, startResp.Data.PPPoE.Job.ID, report)
}

func (c *InspectClient) pollPPReadJob(
	ctx context.Context, jobID string, report *InspectReadReport,
) foundation.Code {
	t0 := time.Now()
	deadline := time.Now().Add(equipment.QueryBudget + 2*time.Second)
	for time.Now().Before(deadline) {
		r := c.authCall(ctx, Request{
			Op: "pppoe.read-status", PPPoE: &equipment.PPInput{JobID: jobID},
		})
		if r.Code != foundation.OK || r.Data == nil || r.Data.PPPoE == nil || r.Data.PPPoE.Job == nil {
			report.Code = string(r.Code)
			return r.Code
		}
		pp := r.Data.PPPoE
		j := *pp.Job
		if j.State != "RUNNING" {
			report.Stages = append(report.Stages, InspectStage{
				Name: "collect", DurationMS: time.Since(t0).Milliseconds(),
			})
			report.Code = string(j.Code)
			if j.PPPoE != nil && j.PPPoE.Quality.Reason != "" {
				report.Reason = j.PPPoE.Quality.Reason
			}
			applyPPReadResultCounts(pp, report)
			return foundation.OK
		}
		time.Sleep(inspectPollInterval)
	}
	report.Code = string(foundation.Deadline)
	return foundation.Deadline
}

func applyPPReadResultCounts(pp *equipment.PPView, report *InspectReadReport) {
	report.Counts["rows"] = pp.Total
	if pp.Read == nil {
		return
	}
	report.Counts["ssh_commands"] = pp.Read.Cost.Commands
	report.Counts["ssh_bytes"] = pp.Read.Cost.Bytes
	if pp.Read.PoolTotal > 0 || pp.Read.PoolsAvailable != nil {
		report.Counts["pools"] = pp.Read.PoolTotal
	}
	if pp.Read.UplinkTotal > 0 || pp.Read.UplinksAvailable != nil {
		report.Counts["uplinks"] = pp.Read.UplinkTotal
	}
	if pp.Read.Cost.Handshake != nil {
		report.Stages = append(report.Stages, InspectStage{
			Name: "ssh_handshake", DurationMS: *pp.Read.Cost.Handshake / int64(time.Millisecond),
		})
	}
}

func (c *InspectClient) executeInspectRadioRead(
	ctx context.Context, d equipment.Device, report *InspectReadReport, raw bool,
) foundation.Code {
	t0 := time.Now()
	startResp := c.authCall(ctx, Request{
		Op: "radio.start",
		Radio: &equipment.RadioInput{
			DeviceID:  d.ID,
			Revision:  d.Revision,
			Operation: uuid.NewString(),
			Mode:      equipment.RadioOnce,
			Family:    equipment.RadioStandalone,
		},
	})
	report.Stages = append(report.Stages, InspectStage{
		Name: "start", DurationMS: time.Since(t0).Milliseconds(),
	})
	if startResp.Code != foundation.OK || startResp.Data == nil ||
		startResp.Data.Radio == nil || startResp.Data.Radio.Job == nil {
		report.Code = string(startResp.Code)
		return startResp.Code
	}
	return c.pollRadioReadJob(ctx, startResp.Data.Radio.Job.ID, report, raw)
}

func (c *InspectClient) pollRadioReadJob(
	ctx context.Context, jobID string, report *InspectReadReport, raw bool,
) foundation.Code {
	t0 := time.Now()
	deadline := time.Now().Add(equipment.QueryBudget + 2*time.Second)
	for time.Now().Before(deadline) {
		r := c.authCall(ctx, Request{
			Op: "radio.status", Radio: &equipment.RadioInput{JobID: jobID},
		})
		if r.Code != foundation.OK || r.Data == nil || r.Data.Radio == nil || r.Data.Radio.Job == nil {
			report.Code = string(r.Code)
			return r.Code
		}
		rv := r.Data.Radio
		j := *rv.Job
		if j.State != "RUNNING" {
			report.Stages = append(report.Stages, InspectStage{
				Name: "collect", DurationMS: time.Since(t0).Milliseconds(),
			})
			applyRadioReadOutcome(rv, j, report, raw)
			return foundation.OK
		}
		time.Sleep(inspectPollInterval)
	}
	report.Code = string(foundation.Deadline)
	return foundation.Deadline
}

func applyRadioReadOutcome(
	rv *equipment.RadioView, j equipment.Job, report *InspectReadReport, raw bool,
) {
	report.Code = string(j.Code)
	reason, failureBytes := extractRadioFailureReason(rv, j)
	if reason != "" {
		report.Reason = reason
	}
	if failureBytes > 0 {
		report.Counts["failure_bytes"] = failureBytes
	}
	if rv == nil || rv.Reading == nil {
		return
	}
	rd := rv.Reading
	if rd.CommandSeconds > 0 {
		report.Stages = append(report.Stages, InspectStage{
			Name: inspectRadioSourceStage(rd.Source), DurationMS: int64(rd.CommandSeconds * 1000),
		})
	}
	report.Counts["interfaces"] = len(rd.Interfaces)
	report.Counts["clients"] = rv.Total
	report.Counts["metrics"] = len(rd.Metrics)
	for i, cl := range rd.Clients {
		if raw {
			report.Items = append(report.Items, fmt.Sprintf("%s (%s %s)", cl.Name, cl.MAC, cl.Login))
		} else {
			report.Items = append(report.Items, fmt.Sprintf("cliente%02d", i+1))
		}
	}
}

func inspectRadioSourceStage(source equipment.CPESource) string {
	if source == equipment.CPESourceWebHTTPS {
		return "web_status_https"
	}
	if source == equipment.CPESourceWeb {
		return "web_status"
	}
	return "ssh_command"
}

func extractRadioFailureReason(rv *equipment.RadioView, j equipment.Job) (string, int) {
	if j.Failure != nil && j.Failure.Reason != "" {
		return j.Failure.Reason, j.Failure.Bytes
	}
	if rv != nil {
		if reason, bytes := readingFailureReason(rv.Reading); reason != "" {
			return reason, bytes
		}
		if reason, bytes := readingFailureReason(rv.CPEReading); reason != "" {
			return reason, bytes
		}
		if rv.APCode != "" && rv.APCode != equipment.OK && rv.APCode != equipment.Partial {
			return string(rv.APCode), 0
		}
		if rv.CPECode != "" && rv.CPECode != equipment.OK && rv.CPECode != equipment.Partial {
			return string(rv.CPECode), 0
		}
	}
	if j.Code == equipment.Partial {
		return string(equipment.Partial), 0
	}
	return "", 0
}

func readingFailureReason(rd *equipment.RadioReading) (string, int) {
	if rd == nil {
		return "", 0
	}
	if rd.Failure != nil && rd.Failure.Reason != "" {
		return rd.Failure.Reason, rd.Failure.Bytes
	}
	if rd.DriverReason != "" {
		return rd.DriverReason, 0
	}
	return "", 0
}

func (c *InspectClient) executeInspectConfigRead(
	ctx context.Context, d equipment.Device, report *InspectReadReport,
) foundation.Code {
	t0 := time.Now()
	saveResp := c.authCallNoRetry(ctx, Request{
		Op: "config.save", Config: &cfgbackup.Input{DeviceID: d.ID},
	})
	report.Stages = append(report.Stages, InspectStage{
		Name: "start", DurationMS: time.Since(t0).Milliseconds(),
	})
	if saveResp.Code != foundation.OK {
		report.Code = string(saveResp.Code)
		if saveResp.Code == foundation.ProfileChanged {
			report.Reason = "empresa ativa mudou, rode de novo"
		}
		return saveResp.Code
	}
	return c.pollConfigReadStatus(ctx, d.ID, report)
}

func (c *InspectClient) pollConfigReadStatus(
	ctx context.Context, deviceID string, report *InspectReadReport,
) foundation.Code {
	t0 := time.Now()
	deadline := time.Now().Add(equipment.QueryBudget + 2*time.Second)
	for time.Now().Before(deadline) {
		r := c.authCall(ctx, Request{
			Op: "config.list", Config: &cfgbackup.Input{DeviceID: deviceID},
		})
		if r.Code != foundation.OK || r.Data == nil || r.Data.Config == nil {
			report.Code = string(r.Code)
			return r.Code
		}
		cv := r.Data.Config
		if !cv.Busy && cv.Status.Code != "RUNNING" {
			report.Stages = append(report.Stages, InspectStage{
				Name: "export", DurationMS: time.Since(t0).Milliseconds(),
			})
			report.Code = string(cv.Status.Code)
			if report.Code == "" {
				report.Code = string(foundation.OK)
			}
			report.Counts["versions"] = len(cv.Versions)
			if len(cv.Versions) > 0 {
				report.Counts["size_bytes"] = cv.Versions[0].Size
			}
			if cv.Status.Unchanged {
				report.Counts["unchanged"] = 1
			}
			return foundation.OK
		}
		time.Sleep(inspectPollInterval)
	}
	report.Code = string(foundation.Deadline)
	return foundation.Deadline
}
