package equipment

import (
	"time"

	"infradesktop/internal/modules/access"
)

const (
	SetPulsePolicyOp    = "inventory.pulse-policy-set"
	RemovePulsePolicyOp = "inventory.pulse-policy-remove"
	ListPulsePoliciesOp = "inventory.pulse-policies"
)

const (
	PulsePingMin   = 10
	PulsePingMax   = 300
	PulseLossesMin = 3
	PulseLossesMax = 10
	PulseReadMin   = 60
	PulseReadMax   = 900
)

type PulsePolicy struct {
	PingSeconds     int `json:"ping_seconds"`
	LossesToOffline int `json:"losses_to_offline"`
	ReadSeconds     int `json:"read_seconds"`
}

type PulsePolicyTarget struct {
	DeviceID string `json:"device_id,omitempty"`
	GroupID  string `json:"group_id,omitempty"`
}

type PulsePolicyRecord struct {
	PulsePolicy
	Revision  uint64 `json:"revision"`
	AlteredAt string `json:"altered_at,omitempty"`
	AlteredBy string `json:"altered_by,omitempty"`
}

type PulsePolicySource struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
}

type PulsePolicySources struct {
	PingSeconds     PulsePolicySource `json:"ping_seconds"`
	LossesToOffline PulsePolicySource `json:"losses_to_offline"`
	ReadSeconds     PulsePolicySource `json:"read_seconds"`
}

type PulsePolicyView struct {
	Own       PulsePolicyRecord  `json:"own"`
	Effective PulsePolicy        `json:"effective"`
	Sources   PulsePolicySources `json:"sources"`
}

func (p PulsePolicy) Valid() bool {
	return validPulseField(p.PingSeconds, PulsePingMin, PulsePingMax) &&
		validPulseField(p.LossesToOffline, PulseLossesMin, PulseLossesMax) &&
		validPulseField(p.ReadSeconds, PulseReadMin, PulseReadMax)
}

func validPulseField(value, floor, ceiling int) bool {
	return value == 0 || value >= floor && value <= ceiling
}

func (t PulsePolicyTarget) Valid() bool {
	if t.DeviceID != "" {
		return t.GroupID == "" && access.ValidCompanyID(t.DeviceID)
	}
	return t.GroupID == "" || access.ValidCompanyID(t.GroupID)
}

func (p PulsePolicy) PingInterval() time.Duration {
	return time.Duration(max(p.PingSeconds, PulsePingMin)) * time.Second
}

func (p PulsePolicy) OfflineLosses() int { return max(p.LossesToOffline, PulseLossesMin) }

func (p PulsePolicy) ReadInterval() time.Duration {
	return time.Duration(max(p.ReadSeconds, PulseReadMin)) * time.Second
}

func (p PulsePolicy) PresenceFreshness() time.Duration {
	return max(90*time.Second, 3*p.PingInterval())
}

func (st *State) PulsePolicyAt(target PulsePolicyTarget) PulsePolicyRecord {
	if target.DeviceID != "" {
		return st.DevicePulsePolicies[target.DeviceID]
	}
	if target.GroupID != "" {
		return st.GroupPulsePolicies[target.GroupID]
	}
	return st.CompanyPulsePolicy
}

func (st *State) SetPulsePolicy(target PulsePolicyTarget, p PulsePolicy, revision uint64) Code {
	return st.PutPulsePolicy(target, PulsePolicyRecord{PulsePolicy: p, Revision: revision})
}

func (st *State) PutPulsePolicy(target PulsePolicyTarget, record PulsePolicyRecord) Code {
	if !target.Valid() || !record.PulsePolicy.Valid() {
		return Invalid
	}

	if !st.hasPulsePolicyTarget(target) {
		return Invalid
	}
	if st.PulsePolicyAt(target).Revision != record.Revision {
		return Revision
	}
	record.Revision++
	if target == (PulsePolicyTarget{}) {
		st.CompanyPulsePolicy = record
	} else if target.GroupID != "" {
		if st.GroupPulsePolicies == nil {
			st.GroupPulsePolicies = make(map[string]PulsePolicyRecord)
		}
		st.GroupPulsePolicies[target.GroupID] = record
	} else {
		if st.DevicePulsePolicies == nil {
			st.DevicePulsePolicies = make(map[string]PulsePolicyRecord)
		}
		st.DevicePulsePolicies[target.DeviceID] = record
	}
	return OK
}

func (st *State) hasPulsePolicyTarget(target PulsePolicyTarget) bool {
	if target == (PulsePolicyTarget{}) {
		return true
	}
	if target.DeviceID != "" {
		for _, d := range st.Devices {
			if d.ID == target.DeviceID {
				return true
			}
		}
		return false
	}
	for _, g := range st.Groups {
		if g.ID == target.GroupID {
			return true
		}
	}
	return false
}

// ResolvePulsePolicy fills each field from the nearest configured source.
func (st *State) ResolvePulsePolicy(deviceID, groupID string) PulsePolicyView {
	view := PulsePolicyView{Own: st.PulsePolicyAt(PulsePolicyTarget{DeviceID: deviceID, GroupID: groupID})}
	if deviceID != "" {
		view.inherit(view.Own.PulsePolicy, PulsePolicySource{Kind: "device", ID: deviceID})
	}
	for depth := 0; groupID != "" && depth < len(st.Groups); depth++ {
		group, ok := pulsePolicyGroup(st.Groups, groupID)
		if !ok {
			break
		}
		view.inherit(st.GroupPulsePolicies[groupID].PulsePolicy, PulsePolicySource{Kind: "group", ID: groupID})
		groupID = group.Parent
	}
	view.inherit(st.CompanyPulsePolicy.PulsePolicy, PulsePolicySource{Kind: "company"})
	view.inherit(PulsePolicy{PulsePingMin, PulseLossesMin, PulseReadMin}, PulsePolicySource{Kind: "default"})
	return view
}

func pulsePolicyGroup(groups []Group, id string) (Group, bool) {
	for _, g := range groups {
		if g.ID == id {
			return g, true
		}
	}
	return Group{}, false
}

func (v *PulsePolicyView) inherit(p PulsePolicy, source PulsePolicySource) {
	if v.Effective.PingSeconds == 0 && p.PingSeconds != 0 {
		v.Effective.PingSeconds, v.Sources.PingSeconds = p.PingSeconds, source
	}
	if v.Effective.LossesToOffline == 0 && p.LossesToOffline != 0 {
		v.Effective.LossesToOffline, v.Sources.LossesToOffline = p.LossesToOffline, source
	}
	if v.Effective.ReadSeconds == 0 && p.ReadSeconds != 0 {
		v.Effective.ReadSeconds, v.Sources.ReadSeconds = p.ReadSeconds, source
	}
}
