package routerssh

import (
	"context"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"time"
)

func (a Adapter) readPPPCatalog(
	ctx context.Context, d equipment.Device, user, secret string, check func() equipment.Code,
) (*equipment.PPReadResult, equipment.Code) {
	start := time.Now()
	connection, code := a.openPPConnection(ctx, d, user, secret, check, equipment.QueryBudget)
	secret = ""
	if code != equipment.OK {
		return nil, code
	}
	defer connection.close()
	connection.catalogBudget()
	text, code := connection.run(pppoeparse.PPPCatalogCommand)
	if code != equipment.OK {
		return nil, code
	}
	rows, limited, code := pppoeparse.ParsePPPCatalog(text)
	if code != equipment.OK {
		return nil, code
	}
	if code = check(); code != equipment.OK {
		return nil, code
	}
	pools := 0
	for _, row := range rows {
		if row.Kind == "pool" {
			pools++
		}
	}
	poolsAvailable := true
	return ppMeasureRead(&equipment.PPReadResult{Scope: equipment.PPPCatalogScope, Started: equipment.PPTime(start),
		Ended: equipment.PPTime(time.Now()), Rows: rows, CatalogLimited: limited,
		PoolTotal: pools, PoolsAvailable: &poolsAvailable})
}
