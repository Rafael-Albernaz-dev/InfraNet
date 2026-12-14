package equipment

import (
	"math"
	"sort"
	"time"
)

type PPAvailabilityWindow struct {
	BaseSeconds int64    `json:"base_seconds"`
	NoBase      bool     `json:"no_base"`
	Percent     *float64 `json:"percent,omitempty"`
}

type PPSessionAvailability struct {
	Days7  PPAvailabilityWindow `json:"days_7"`
	Days30 PPAvailabilityWindow `json:"days_30"`
}

type PPAvailabilityInterval struct {
	Start, End time.Time
	Gap        bool
}

type availabilityBoundary struct {
	at         time.Time
	online     int
	collectGap int
}

func CalcPPSessionAvailability(now time.Time, intervals []PPAvailabilityInterval, removed bool) PPSessionAvailability {
	boundaries, first := availabilityBoundaries(now, intervals)
	if first.IsZero() {
		return PPSessionAvailability{Days7: PPAvailabilityWindow{NoBase: true}, Days30: PPAvailabilityWindow{NoBase: true}}
	}
	return PPSessionAvailability{
		Days7:  availabilityWindow(now.Add(-7*24*time.Hour), first, boundaries, removed),
		Days30: availabilityWindow(now.Add(-30*24*time.Hour), first, boundaries, removed),
	}
}

func availabilityBoundaries(now time.Time, intervals []PPAvailabilityInterval) ([]availabilityBoundary, time.Time) {
	boundaries := make([]availabilityBoundary, 0, 2*len(intervals)+1)
	var first time.Time
	for _, interval := range intervals {
		end := interval.End
		if end.IsZero() || end.After(now) {
			end = now
		}
		if interval.Start.After(end) {
			continue
		}
		if !interval.Gap && (first.IsZero() || interval.Start.Before(first)) {
			first = interval.Start
		}
		if interval.Start.Equal(end) {
			continue
		}
		from, to := availabilityBoundary{at: interval.Start}, availabilityBoundary{at: end}
		if interval.Gap {
			from.collectGap, to.collectGap = 1, -1
		} else {
			from.online, to.online = 1, -1
		}
		boundaries = append(boundaries, from, to)
	}
	sort.Slice(boundaries, func(i, j int) bool { return boundaries[i].at.Before(boundaries[j].at) })
	return append(boundaries, availabilityBoundary{at: now}), first
}

func availabilityWindow(start, first time.Time, boundaries []availabilityBoundary, removed bool) PPAvailabilityWindow {
	if first.After(start) {
		start = first
	}
	var online, base time.Duration
	var sessions, gaps int
	// A segment contributes at most once, even when several sessions or gaps overlap.
	for _, edge := range boundaries {
		if edge.at.After(start) {
			elapsed := edge.at.Sub(start)
			if gaps == 0 {
				base += elapsed
				if sessions > 0 {
					online += elapsed
				}
			}
			start = edge.at
		}
		sessions += edge.online
		gaps += edge.collectGap
	}
	r := PPAvailabilityWindow{BaseSeconds: int64(base / time.Second), NoBase: removed || base < time.Hour}
	if !r.NoBase {
		percent := math.Round(1000*float64(online)/float64(base)) / 10
		r.Percent = &percent
	}
	return r
}
