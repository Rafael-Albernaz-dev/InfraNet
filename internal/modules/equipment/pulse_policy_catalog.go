package equipment

type PulsePolicyCatalog struct {
	ReadAt  string              `json:"read_at"`
	Default PulsePolicyView     `json:"default"`
	Rules   []PulsePolicyRule   `json:"rules"`
	Targets []PulsePolicyOption `json:"targets"`
	Devices []PulsePolicyDevice `json:"devices"`
}

type PulsePolicyOption struct {
	Target    PulsePolicyTarget `json:"target"`
	Name      string            `json:"name"`
	Path      string            `json:"path,omitempty"`
	Role      Role              `json:"role,omitempty"`
	Inherited PulsePolicy       `json:"inherited"`
	Revision  uint64            `json:"revision"`
	Devices   int               `json:"devices"`
}

type PulsePolicyRule struct {
	PulsePolicyOption
	Policy    PulsePolicyRecord `json:"policy"`
	Effective PulsePolicy       `json:"effective"`
	InUse     int               `json:"in_use"`
}

type PulsePolicyDevice struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Group   string             `json:"group,omitempty"`
	Role    Role               `json:"role"`
	ReadSSH bool               `json:"read_ssh"`
	Policy  PulsePolicy        `json:"effective"`
	Sources PulsePolicySources `json:"sources"`
}
