package pulse

import (
	"sort"
	"sync"
	"time"
)

const (
	burstMinMembers = 3
	burstWindow     = 2 * time.Minute
)

type observation struct {
	target                  Target
	status                  DeviceStatus
	failures                int
	firstFailure, offlineAt time.Time
	outcome                 Outcome
	repliedNow              bool
	changedPolicy           bool
}

type activeBurst struct {
	start   time.Time
	members map[string]bool
}

type offlineMember struct {
	id           string
	firstFailure time.Time
}

type Tracker struct {
	mu             sync.Mutex
	devices        map[string]*observation
	bursts         []*activeBurst
	roundComplete  bool
	localDownAt    time.Time
	localCheckedAt time.Time
}

func NewTracker() *Tracker { return &Tracker{devices: map[string]*observation{}} }
func (t *Tracker) Sync(targets []Target) {
	t.mu.Lock()
	defer t.mu.Unlock()
	next := make(map[string]*observation, len(targets))
	for _, target := range targets {
		old := t.devices[target.ID]
		if old == nil || old.target.ID != target.ID || old.target.Address != target.Address || old.target.Edge != target.Edge {
			old = &observation{target: target}
		} else {
			old.setTarget(target)
		}
		next[target.ID] = old
	}
	t.devices = next
	if len(t.devices) == 0 {
		t.roundComplete = false
	} else if t.allChecked() {
		t.roundComplete = true
	}
}
func (t *Tracker) Record(target Target, outcome Outcome, now time.Time) {
	t.recordScheduled(target, Sample{At: now, Outcome: outcome}, now)
}

func (t *Tracker) recordScheduled(target Target, sample Sample, scheduled time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := t.devices[target.ID]
	if d == nil || d.target.Address != target.Address || d.target.Policy != target.Policy {
		return
	}
	now, outcome := sample.At, sample.Outcome
	network := t.network(now)
	previous := t.deviceStatus(d, now, network).State
	if outcome == Reply && network == NoResponse && t.localDownAt.IsZero() {
		t.resetFailingOthers(d)
	}
	d.status.CheckedAt, d.status.ScheduledAt, d.outcome = now, scheduled, outcome
	d.status.ProbeSample = sample
	switch outcome {
	case Reply:
		if previous != Online {
			d.status.Since = now
		}
		d.status.State, d.status.LastReply, d.repliedNow = Online, now, true
		d.clearLosses()
		d.changedPolicy = false
	case NoReply:
		if !t.localDownAt.IsZero() {
			break
		}
		d.failures++
		if d.failures == 1 {
			d.firstFailure = now
		}
		if d.failures == d.target.Policy.OfflineLosses() {
			d.offlineAt = now
		}
	}
	if !t.roundComplete && t.allChecked() {
		t.roundComplete = true
	}
}

func (t *Tracker) setLocalOnline(online bool, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Before(t.localCheckedAt) {
		return
	}
	t.localCheckedAt = now
	if online && !t.localDownAt.IsZero() {
		t.resetFailingOthers(nil)
		t.localDownAt = time.Time{}
	}
	if !online && t.localDownAt.IsZero() {
		t.localDownAt = now
	}
}
func (t *Tracker) resetFailingOthers(recovered *observation) {
	for _, other := range t.devices {
		if other != recovered && other.failures > 0 {
			other.status.State = Unknown
			other.clearLosses()
		}
	}
}
func (t *Tracker) allChecked() bool {
	if len(t.devices) == 0 {
		return false
	}
	for _, d := range t.devices {
		if d.status.CheckedAt.IsZero() {
			return false
		}
	}
	return true
}
func (t *Tracker) Snapshot(now time.Time) Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	net := t.network(now)
	snap := Snapshot{
		Devices:      map[string]DeviceStatus{},
		Network:      net,
		NetworkSince: t.networkSince(net),
	}
	if net == NoResponse {
		snap.Reason = ReasonNoReply
		if !t.localDownAt.IsZero() {
			snap.Reason = ReasonLocalOffline
		}
	}
	var offline []offlineMember
	for id, d := range t.devices {
		status := t.deviceStatus(d, now, snap.Network)
		snap.Devices[id] = status
		if status.State == Offline && d.repliedNow && !status.InMaintenance {
			offline = append(offline, offlineMember{id: id, firstFailure: d.firstFailure})
		}
	}
	snap.Bursts = t.reconcileBursts(offline)
	if net == NetworkOK {
		snap.EdgeDownSince = t.edgeDownSince(now)
	}
	return snap
}
func stale(at, now time.Time, freshFor time.Duration) bool {
	return at.IsZero() || now.Sub(at) > freshFor
}

func (d *observation) fresh(now time.Time) bool {
	return !stale(d.status.CheckedAt, now, d.target.Policy.PresenceFreshness())
}

func (d *observation) clearLosses() {
	d.failures, d.firstFailure, d.offlineAt = 0, time.Time{}, time.Time{}
}

func (d *observation) setTarget(target Target) {
	if d.target.Policy != target.Policy {
		if d.failures >= d.target.Policy.OfflineLosses() {
			d.status.State = Unknown
		}
		d.clearLosses()
		d.changedPolicy = true
	}
	d.target = target
}
func (d *observation) isEdgeReference() bool {
	return d.target.Edge && !d.status.LastReply.IsZero()
}
func (t *Tracker) otherReplied(d *observation) bool {
	for _, other := range t.devices {
		if other != d && other.status.LastReply.After(d.firstFailure) {
			return true
		}
	}
	return false
}
func (t *Tracker) network(now time.Time) Network {
	if !t.localDownAt.IsZero() {
		return NoResponse
	}
	blocked, checked, silent := 0, 0, 0
	var latestReply, latestBlocked time.Time
	for _, d := range t.devices {
		if d.status.LastReply.After(latestReply) {
			latestReply = d.status.LastReply
		}
		if d.outcome == ProbeUnavailable {
			blocked++
			if d.status.CheckedAt.After(latestBlocked) {
				latestBlocked = d.status.CheckedAt
			}
		}
		if d.fresh(now) {
			checked++
			if d.failures > 0 {
				silent++
			}
		}
	}
	if blocked > 0 && !latestReply.After(latestBlocked) {
		return ProbeBlocked
	}
	if !t.roundComplete {
		return NetworkOK
	}
	if checked > 0 && silent == checked {
		return NoResponse
	}
	return NetworkOK
}

func (t *Tracker) edgeDownSince(now time.Time) time.Time {
	edges, edgesDown, otherReplying := 0, 0, 0
	var latestFailure, latestOtherReply time.Time
	for _, d := range t.devices {
		if d.isEdgeReference() {
			edges++
			if d.fresh(now) && d.failures >= d.target.Policy.OfflineLosses() {
				edgesDown++
				if d.firstFailure.After(latestFailure) {
					latestFailure = d.firstFailure
				}
			}
			continue
		}
		if d.fresh(now) && d.failures == 0 && !d.status.LastReply.IsZero() {
			otherReplying++
			if d.status.LastReply.After(latestOtherReply) {
				latestOtherReply = d.status.LastReply
			}
		}
	}
	if edges > 0 && edgesDown == edges && otherReplying > 0 && latestOtherReply.After(latestFailure) {
		return latestFailure
	}
	return time.Time{}
}

func (t *Tracker) networkSince(net Network) time.Time {
	if net != NoResponse {
		return time.Time{}
	}
	if !t.localDownAt.IsZero() {
		return t.localDownAt
	}
	var latestReply, earliestFailure time.Time
	for _, d := range t.devices {
		if d.status.LastReply.After(latestReply) {
			latestReply = d.status.LastReply
		}
		if !d.firstFailure.IsZero() && (earliestFailure.IsZero() || d.firstFailure.Before(earliestFailure)) {
			earliestFailure = d.firstFailure
		}
	}
	if !latestReply.IsZero() {
		return latestReply
	}
	return earliestFailure
}

func (t *Tracker) deviceStatus(d *observation, now time.Time, network Network) DeviceStatus {
	status := d.status
	status.Address = d.target.Address
	status.InMaintenance = d.target.InMaintenance(now)
	if d.outcome == ProbeUnavailable || !d.fresh(now) || network == NoResponse || network == ProbeBlocked {
		status.State = Unknown
	} else if d.failures >= d.target.Policy.OfflineLosses() && t.otherReplied(d) {
		status.State, status.Since = Offline, status.LastReply
		if status.Since.IsZero() {
			status.Since = d.offlineAt
		}
		if d.changedPolicy && status.Since.Before(d.firstFailure) {
			status.Since = d.firstFailure
		}
	}
	return status
}

func (t *Tracker) reconcileBursts(offline []offlineMember) []Burst {
	sort.Slice(offline, func(i, j int) bool {
		if !offline[i].firstFailure.Equal(offline[j].firstFailure) {
			return offline[i].firstFailure.Before(offline[j].firstFailure)
		}
		return offline[i].id < offline[j].id
	})
	assigned := t.pruneActiveBursts(offline)
	t.openNewBursts(offline, assigned)
	if len(t.bursts) == 0 {
		return nil
	}
	sort.Slice(t.bursts, func(i, j int) bool { return t.bursts[i].start.Before(t.bursts[j].start) })
	out := make([]Burst, 0, len(t.bursts))
	for _, b := range t.bursts {
		members := make([]string, 0, len(b.members))
		for id := range b.members {
			members = append(members, id)
		}
		sort.Strings(members)
		out = append(out, Burst{Start: b.start, Members: members})
	}
	return out
}

func (t *Tracker) pruneActiveBursts(offline []offlineMember) map[string]bool {
	offlineSet := make(map[string]bool, len(offline))
	for _, m := range offline {
		offlineSet[m.id] = true
	}
	kept := make([]*activeBurst, 0, len(t.bursts))
	assigned := map[string]bool{}
	for _, b := range t.bursts {
		if !burstHasOfflineMember(b, offlineSet) {
			continue
		}
		for _, m := range offline {
			if assigned[m.id] || m.firstFailure.IsZero() {
				continue
			}
			if !m.firstFailure.Before(b.start) && m.firstFailure.Sub(b.start) <= burstWindow {
				b.members[m.id] = true
			}
		}
		for id := range b.members {
			assigned[id] = true
		}
		kept = append(kept, b)
	}
	t.bursts = kept
	return assigned
}

func burstHasOfflineMember(b *activeBurst, offlineSet map[string]bool) bool {
	for id := range b.members {
		if offlineSet[id] {
			return true
		}
	}
	return false
}

func (t *Tracker) openNewBursts(offline []offlineMember, assigned map[string]bool) {
	var unassigned []offlineMember
	for _, m := range offline {
		if !assigned[m.id] && !m.firstFailure.IsZero() {
			unassigned = append(unassigned, m)
		}
	}
	for i := 0; i < len(unassigned); {
		end := i + 1
		for end < len(unassigned) && unassigned[end].firstFailure.Sub(unassigned[i].firstFailure) <= burstWindow {
			end++
		}
		if end-i >= burstMinMembers {
			members := make(map[string]bool, end-i)
			for k := i; k < end; k++ {
				members[unassigned[k].id] = true
			}
			t.bursts = append(t.bursts, &activeBurst{start: unassigned[i].firstFailure, members: members})
			i = end
			continue
		}
		i++
	}
}
