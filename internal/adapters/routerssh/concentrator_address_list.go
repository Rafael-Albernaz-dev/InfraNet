package routerssh

import (
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
)

type addressListCount struct {
	total   int
	dynamic int
	timed   int
}

func readAddressListSummary(conn *ppConnection, major string, result *equipment.PPReadResult) equipment.Code {
	counts := map[string]addressListCount{}
	code := conn.stream(deviceparse.ConcAddressSummaryCommand(major), func(line string) equipment.Code {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			return equipment.Partial
		}
		name, valid := routeros.Unescape(parts[0])
		if !valid || name == "" {
			return equipment.Partial
		}
		count := counts[name]
		count.total++
		if parts[1] == "true" || parts[1] == "yes" {
			count.dynamic++
		}
		if parts[2] != "" && parts[2] != "0s" && parts[2] != "none" {
			count.timed++
		}
		counts[name] = count
		return equipment.OK
	})
	if code != equipment.OK {
		return code
	}
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		count := counts[name]
		result.Rows = append(result.Rows, inventoryReadRow("address-lists", map[string]string{
			"name": name, "count": strconv.Itoa(count.total), "dynamic": strconv.Itoa(count.dynamic), "timed": strconv.Itoa(count.timed),
		}))
	}
	return equipment.OK
}

func inventoryReadRow(kind string, fields map[string]string) equipment.PPReadRow {
	return equipment.PPReadRow{Kind: kind, Conc: &equipment.ConcentratorData{Fields: fields}}
}

type addressPage struct {
	query  equipment.ConcAddressQuery
	logins map[netip.Addr]string
	search string
	offset int
	count  int
	rows   []equipment.PPReadRow
	record strings.Builder
}

func readAddressListPage(conn *ppConnection, target *equipment.PPReadTarget, result *equipment.PPReadResult) equipment.Code {
	if target == nil || !equipment.ValidConcAddressQuery(result.Scope, target.AddressQuery) {
		return equipment.Invalid
	}
	query := *target.AddressQuery
	logins, code := readAddressListLogins(conn)
	if code != equipment.OK {
		return code
	}
	page := addressPage{query: query, logins: logins, search: strings.ToLower(strings.TrimSpace(query.Search)),
		offset: query.Page * equipment.ConcAddressPageSize}
	code = conn.stream(deviceparse.ConcAddressDetailsCommand(query.List), page.consume)
	if code != equipment.OK {
		return code
	}
	if code = page.flush(); code != equipment.OK {
		return code
	}
	result.Rows = append(result.Rows, inventoryReadRow("address-page", map[string]string{
		"total": strconv.Itoa(page.count), "limit": strconv.Itoa(equipment.ConcAddressPageSize),
	}))
	result.Rows = append(result.Rows, page.rows...)
	return equipment.OK
}

func readAddressListLogins(conn *ppConnection) (map[netip.Addr]string, equipment.Code) {
	logins := map[netip.Addr]string{}
	code := conn.stream(deviceparse.ConcAddressPPPoECommand, func(line string) equipment.Code {
		value, rawLogin, ok := strings.Cut(line, "\t")
		addr, err := netip.ParseAddr(value)
		login, valid := routeros.Unescape(rawLogin)
		if !ok || !valid {
			return equipment.Partial
		}
		if err == nil && login != "" {
			addr = addr.Unmap()
			if previous, found := logins[addr]; !found || previous == login {
				logins[addr] = login
			} else {
				logins[addr] = ""
			}
		}
		return equipment.OK
	})
	return logins, code
}

func (p *addressPage) consume(line string) equipment.Code {
	if deviceparse.IsConcentratorRecordStart(line) {
		if code := p.flush(); code != equipment.OK {
			return code
		}
	}
	p.record.WriteString(line)
	p.record.WriteByte('\n')
	if p.record.Len() > 8192 {
		return equipment.Limit
	}
	return equipment.OK
}

func (p *addressPage) flush() equipment.Code {
	if p.record.Len() == 0 {
		return equipment.OK
	}
	rows, code := deviceparse.ParseConcentratorOutput("address-list", p.record.String(), time.Time{})
	p.record.Reset()
	if code != equipment.OK {
		return code
	}
	for _, row := range rows {
		p.include(row)
	}
	return equipment.OK
}

func (p *addressPage) include(row equipment.PPReadRow) {
	fields := row.Conc.Fields
	if fields["list"] != p.query.List {
		return
	}
	if address, err := netip.ParseAddr(strings.TrimSuffix(fields["address"], "/32")); err == nil {
		fields["login"] = p.logins[address.Unmap()]
	}
	text := strings.ToLower(fields["address"] + "\n" + fields["login"] + "\n" + fields["comment"])
	if !strings.Contains(text, p.search) {
		return
	}
	if p.count >= p.offset && len(p.rows) < equipment.ConcAddressPageSize {
		p.rows = append(p.rows, row)
	}
	p.count++
}
