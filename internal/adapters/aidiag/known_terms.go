package aidiag

import (
	"context"
	"sort"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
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
