package equipment

import "context"

// RadioReadSession owns a bounded, authorized read window. Transport details
// stay in the adapter. The rich read is separate from the ten measured ticks.
type RadioReadSession interface {
	Initial() (*RadioReading, Code)
	Tick() (*RadioReading, Code)
	Probe() (RadioLoad, Code)
	Close()
}

type RadioSessionTarget struct {
	Device Device
	Family RadioFamily
	Link   *RadioLink
}

type RadioSessionRemote interface {
	OpenRadioSession(context.Context, RadioSessionTarget, string, string, func() Code) (RadioReadSession, Code)
}
