package pulse

import "time"

// phaseDue spreads initial work over the full interval. Subsequent rounds use
// deadlines, so a skipped tick can be picked up on the next available tick.
func phaseDue(id string, interval time.Duration, tick int, at time.Time) time.Time {
	seconds := int(interval / time.Second)
	phase := slotHash(id, seconds)
	return at.Add(time.Duration((phase-tick%seconds+seconds)%seconds) * time.Second)
}

func rephaseDue(id string, interval, floor time.Duration, tick int, at, last time.Time) time.Time {
	due := phaseDue(id, interval, tick, at)
	if earliest := last.Add(floor); due.Before(earliest) {
		due = earliest
	}
	return due
}

// The ticker runs once a second. Sub-millisecond jitter around a deadline
// must not postpone every subsequent probe by a full tick.
func tickDue(at, due time.Time) bool {
	return at.Sub(due) >= -time.Millisecond
}
