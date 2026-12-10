package equipment

import "context"

type InterfaceAPMove struct {
	AP           string `json:"ap_id"`
	Concentrator string `json:"concentrator_id"`
	From         string `json:"from_interface"`
	To           string `json:"to_interface"`
	Revision     uint64 `json:"revision"`
	Operation    string `json:"operation_id,omitempty"`
	Append       bool   `json:"append,omitempty"`
}

type APMapDivergence struct {
	InterfaceAPMove
	ProofAt  string `json:"-"`
	Matching int    `json:"matching"`
	Total    int    `json:"total"`
}

type APMapStore interface {
	InterfaceAPRevision(context.Context, string) (uint64, Code)
	SaveAPMapDivergences(context.Context, string, uint64, map[string]APMapDivergence) Code
	APMapDivergence(context.Context, string, string) (*APMapDivergence, Code)
	CorrectInterfaceAP(context.Context, string, InterfaceAPMove) Code
}
