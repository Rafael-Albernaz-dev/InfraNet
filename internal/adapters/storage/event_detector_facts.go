package storage

import (
	"slices"
	"time"
)

type detectorFacts map[detectorKey][]detectorProof

func (f detectorFacts) record(rule detectorRule, device, subject string, at time.Time, summary string) {
	if subject == "" || at.IsZero() {
		return
	}
	k := detectorKey{rule.kind, device, subject}
	f[k] = append(f[k], detectorProof{at, summary})
}

func (r *detectorRound) evaluateFacts(rule detectorRule, facts detectorFacts, trigger, quiet time.Duration) {
	seen := map[detectorKey]bool{}
	from := r.now.Add(-trigger)
	for k, proof := range facts {
		slices.SortStableFunc(proof, func(a, b detectorProof) int { return a.at.Compare(b.at) })
		last := proof[len(proof)-1].at
		if !last.After(r.now.Add(-quiet)) {
			continue
		}
		seen[k] = true
		fresh := slices.DeleteFunc(proof, func(p detectorProof) bool { return p.at.Before(from) })
		if len(fresh) == 0 {
			continue
		}
		r.add(detectorSignal{rule: rule, device: k.device, subject: k.subject, first: fresh[0].at,
			last: last, count: len(fresh), raise: len(fresh) >= 3, proof: fresh})
	}
	r.closeQuiet(rule, quiet, seen)
}
