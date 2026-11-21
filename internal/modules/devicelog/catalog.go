package devicelog

import "infradesktop/internal/modules/equipment"

const catalogPageSize = 200

// CatalogLogins collects the same catalog screens for every log output.
func CatalogLogins(readPage func(equipment.PPInput) (*equipment.PPView, equipment.Code)) (map[string]bool, equipment.Code) {
	logins := map[string]bool{}
	for _, screen := range []string{"secrets", "l2tp", "removed"} {
		if code := collectCatalogScreen(logins, screen, readPage); code != equipment.OK {
			return nil, code
		}
	}
	return logins, equipment.OK
}

func collectCatalogScreen(
	logins map[string]bool, screen string, readPage func(equipment.PPInput) (*equipment.PPView, equipment.Code),
) equipment.Code {
	in := equipment.PPInput{PPPQuery: &equipment.PPPQuery{Screen: screen, PageSize: catalogPageSize}}
	seen := map[string]bool{}
	total := -1
	for {
		page, code := readPage(in)
		if code != equipment.OK {
			return code
		}
		if !validCatalogPage(page, in.Offset, total) {
			return equipment.Unavailable
		}
		total = page.Total
		in.Offset += len(page.Entries)
		for _, e := range page.Entries {
			if e.Name != "" {
				logins[e.Name] = true
			}
		}
		if !page.More {
			return equipment.OK
		}
		if page.Next != "" && seen[page.Next] {
			return equipment.Unavailable
		}
		seen[page.Next] = true
		in.Cursor = page.Next
	}
}

func validCatalogPage(page *equipment.PPView, offset, expectedTotal int) bool {
	if page == nil || (expectedTotal != -1 && page.Total != expectedTotal) {
		return false
	}
	if page.Total < 0 || page.Total > equipment.MaxDevices*equipment.PPPMaxSecrets {
		return false
	}
	end := offset + len(page.Entries)
	return end <= page.Total && page.More == (end < page.Total) && (!page.More || end > offset)
}
