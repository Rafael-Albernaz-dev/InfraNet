package equipment

import "context"

type PingUpdate struct {
	Rows    []PPReadRow
	Summary string
	Next    int
	Done    bool
	Code    Code
}

type PingObserver interface {
	WaitPing(context.Context, Command, int) PingUpdate
}
