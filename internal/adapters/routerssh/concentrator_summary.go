package routerssh

import (
	"context"
	"strconv"
	"time"

	"infradesktop/internal/adapters/icmpprobe"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func collectSummaryResources(
	ctx context.Context, conn *ppConnection, address string, origin time.Time,
) (*equipment.PPReadResult, equipment.Code) {
	raw, code := conn.run(deviceparse.ConcSummaryCommand)
	if code != equipment.OK {
		return nil, code
	}
	rows, code := deviceparse.ParseConcSummary(raw)
	if code != equipment.OK {
		return nil, code
	}
	sample := (icmpprobe.Probe{}).ProbeSample(ctx, address)
	if ctx.Err() != nil {
		return nil, contextErrorCode(ctx)
	}
	addSummaryPing(rows[0].Conc.Fields, sample)
	result := &equipment.PPReadResult{
		Scope: equipment.ConcSummary, Started: equipment.PPTime(origin), Rows: rows,
	}
	return finishConcentratorRead(conn, result, origin)
}

func addSummaryPing(fields map[string]string, sample pulse.Sample) {
	switch sample.Outcome {
	case pulse.Reply:
		fields["loss"] = "0"
		if sample.RTT > 0 {
			fields["latency"] = strconv.FormatFloat(float64(sample.RTT)/float64(time.Millisecond), 'f', 2, 64)
		}
	case pulse.NoReply:
		fields["loss"] = "100"
	}
}
