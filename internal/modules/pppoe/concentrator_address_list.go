package pppoe

import (
	"time"

	"infradesktop/internal/modules/equipment"
)

func prepareAddressListPage(in PPInput) (*PPReadTarget, Code) {
	if in.ObservationID != "" || len(in.RowIDs) != 0 || !equipment.ValidConcAddressQuery(in.Scope, in.AddressQuery) {
		return nil, Invalid
	}
	query := *in.AddressQuery
	return &PPReadTarget{AddressQuery: &query, Prepared: time.Now()}, OK
}
