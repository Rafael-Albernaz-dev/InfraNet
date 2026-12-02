package aidiag

import (
	"context"
	"sort"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

type KnownTerm struct {
	Value   string
	Kind    domaidiag.EntityKind
	AliasOf string
}

type KnownTermsProvider interface {
	KnownTerms(ctx context.Context, companyID string) []KnownTerm
}

func (p *Pseudonymizer) replaceKnownTerms(
	ctx context.Context, companyID, text string, terms []KnownTerm,
) (string, error) {
	cleaned := dedupeKnownTerms(terms)
	out := text
	for _, term := range cleaned {
		if !containsFold(out, term.Value) {
			continue
		}
		target := term.AliasOf
		if target == "" {
			target = term.Value
		}
		alias, err := p.Pseudonymize(ctx, companyID, term.Kind, target)
		if err != nil {
			return "", err
		}
		out = replaceAllFold(out, term.Value, alias)
	}
	return out, nil
}

func dedupeKnownTerms(terms []KnownTerm) []KnownTerm {
	cleaned := make([]KnownTerm, 0, len(terms))
	seen := make(map[string]bool, len(terms))
	for _, term := range terms {
		v := strings.TrimSpace(term.Value)
		if len(v) < 2 || aliasTokenRe.MatchString(v) {
			continue
		}
		key := strings.ToLower(v)
		if seen[key] {
			continue
		}
		seen[key] = true
		kind := term.Kind
		if kind == "" {
			kind = domaidiag.KindClient
		}
		cleaned = append(cleaned, KnownTerm{Value: v, Kind: kind, AliasOf: strings.TrimSpace(term.AliasOf)})
	}
	sort.Slice(cleaned, func(i, j int) bool { return len(cleaned[i].Value) > len(cleaned[j].Value) })
	return cleaned
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

func replaceAllFold(s, old, replacement string) string {
	lowerS := strings.ToLower(s)
	lowerOld := strings.ToLower(old)
	if lowerOld == "" || !strings.Contains(lowerS, lowerOld) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	start := 0
	for {
		idx := strings.Index(lowerS[start:], lowerOld)
		if idx < 0 {
			b.WriteString(s[start:])
			break
		}
		b.WriteString(s[start : start+idx])
		b.WriteString(replacement)
		start += idx + len(lowerOld)
	}
	return b.String()
}

// CollectKnownTerms gathers company-known device names/addresses, PPP logins,
// and any extra reader-provided client names/addresses so free text never leaks them.
func CollectKnownTerms(ctx context.Context, reader domaidiag.NetworkReader, companyID string) []KnownTerm {
	if reader == nil || companyID == "" {
		return nil
	}
	var terms []KnownTerm
	devs, code := reader.ListDevices(ctx, companyID)
	if code == domaidiag.CodeOK {
		for _, d := range devs {
			if d.Name != "" {
				terms = append(terms, KnownTerm{Value: d.Name, Kind: domaidiag.KindDevice, AliasOf: d.ID})
			}
			if d.Address != "" {
				terms = append(terms, KnownTerm{Value: d.Address, Kind: domaidiag.KindDevice, AliasOf: d.ID})
			}
		}
	}
	terms = appendEventTerms(ctx, reader, companyID, terms)
	terms = appendSessionTerms(ctx, reader, companyID, devs, terms)
	if extra, ok := reader.(KnownTermsProvider); ok {
		terms = append(terms, extra.KnownTerms(ctx, companyID)...)
	}
	return terms
}

func appendEventTerms(
	ctx context.Context, reader domaidiag.NetworkReader, companyID string, terms []KnownTerm,
) []KnownTerm {
	events, code := reader.ListEvents(ctx, companyID, "", 0, "")
	if code != domaidiag.CodeOK {
		return terms
	}
	for _, ev := range events {
		if ev.Login != "" {
			terms = append(terms, KnownTerm{Value: ev.Login, Kind: domaidiag.KindClient})
		}
	}
	return terms
}

func appendSessionTerms(
	ctx context.Context, reader domaidiag.NetworkReader, companyID string, devs []equipment.Device, terms []KnownTerm,
) []KnownTerm {
	sessions, code := reader.ListPPPoESessions(ctx, companyID, "")
	if code == domaidiag.CodeOK && len(sessions) == 0 && len(devs) > 0 {
		for _, d := range devs {
			if devSessions, dc := reader.ListPPPoESessions(ctx, companyID, d.ID); dc == domaidiag.CodeOK {
				sessions = append(sessions, devSessions...)
			}
		}
	}
	for _, sess := range sessions {
		if sess.Login != "" {
			terms = append(terms, KnownTerm{Value: sess.Login, Kind: domaidiag.KindClient})
		}
		if sess.Address != "" {
			terms = append(terms, KnownTerm{Value: sess.Address, Kind: domaidiag.KindIP})
		}
		if sess.CallerID != "" {
			terms = append(terms, KnownTerm{Value: sess.CallerID, Kind: domaidiag.KindMAC})
		}
	}
	return terms
}
