package aidiag

import (
	"context"
	"net/netip"
	"regexp"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
)

var (
	secretLineRe = regexp.MustCompile(
		`(?im)^.*(?:\b(?:trap-)?(?:secret|password|passwd|community|psk|wpa-pre-shared-key|private-key|passphrase)\b\s*[:=].*)$`,
	)
	commentLineRe  = regexp.MustCompile(`(?m)^[ \t0-9A-Z*]*;;;[^\r\n]*$`)
	commentFieldRe = regexp.MustCompile(`(?i)\bcomment\s*[:=]\s*(?:"(?:\\.|[^"\\])*"|[^\s,;]+)`)
	macRe          = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	ipv4Re         = regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`)
	ipv6Re         = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}\b`)
	emailRe        = regexp.MustCompile(`(?i)\b[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}\b`)
	streetRe       = regexp.MustCompile(
		`(?i)\b(?:rua|avenida|av\.?|travessa|alameda|rodovia|estrada|praca)\s+[a-z0-9\p{L}.' -]{2,60}`,
	)
	pppAngleLoginRe = regexp.MustCompile(`<pppoe-([^>\r\n]+)>`)
	pppLogUserRe    = regexp.MustCompile(`(?i)\b(user|account)\s+([^\s,;:"']+)`)
	assignKeyValRe  = regexp.MustCompile(
		`(?i)\b(name|user|login|username|radio-name|identity|devicename|ssid|essid|caller-id|` +
			`serial-number|serial|hostname|host|endereco|cliente|customer)=("(?:\\.|[^"\\])*"|[^\s,;]+)`,
	)
	colonKeyValRe = regexp.MustCompile(
		`(?im)^([ \t]*(?:name|user|login|username|radio-name|identity|device name|ssid|essid|caller-id|` +
			`serial-number|serial|hostname|endereco|cliente|customer)[ \t]*:[ \t]*)([^\r\n]+)$`,
	)
	aliasTokenRe = regexp.MustCompile(`\b(?:cliente|equip|ip|mac|end|iface|serial)-[0-9]{4,}\b`)
)

type Pseudonymizer struct {
	store domaidiag.PseudonymStore
}

func NewPseudonymizer(store domaidiag.PseudonymStore) *Pseudonymizer {
	return &Pseudonymizer{store: store}
}

func (p *Pseudonymizer) Pseudonymize(
	ctx context.Context, companyID string, kind domaidiag.EntityKind, realValue string,
) (string, error) {
	trimmed := strings.TrimSpace(realValue)
	if trimmed == "" {
		return "", nil
	}
	if kind == domaidiag.KindMAC {
		trimmed = strings.ToUpper(strings.ReplaceAll(trimmed, "-", ":"))
	}
	return p.store.LookupOrCreate(ctx, companyID, kind, trimmed)
}

// ScrubText removes secrets/comments and replaces all IPs, MACs, logins, client names,
// street addresses, and sensitive key/value fields with stable company-scoped pseudonyms.
func (p *Pseudonymizer) ScrubText(
	ctx context.Context, companyID, text string, knownSensitive []string,
) (string, error) {
	terms := make([]KnownTerm, 0, len(knownSensitive))
	for _, s := range knownSensitive {
		terms = append(terms, KnownTerm{Value: s, Kind: domaidiag.KindClient})
	}
	return p.ScrubTextWithTerms(ctx, companyID, text, terms)
}

// ScrubTextWithTerms replaces secrets, comments, typed company-known terms
// (case-insensitively, longest first), and structured/regex PII with stable pseudonyms.
func (p *Pseudonymizer) ScrubTextWithTerms(
	ctx context.Context, companyID, text string, terms []KnownTerm,
) (string, error) {
	if text == "" {
		return "", nil
	}
	out := secretLineRe.ReplaceAllString(text, "[segredo omitido]")
	out = commentLineRe.ReplaceAllString(out, ";;; [omitido]")
	out = commentFieldRe.ReplaceAllString(out, "comment=[omitido]")

	var err error
	out, err = p.replaceKnownTerms(ctx, companyID, out, terms)
	if err != nil {
		return "", err
	}
	out, err = p.replaceRegexKind(ctx, companyID, out, macRe, domaidiag.KindMAC)
	if err != nil {
		return "", err
	}
	out, err = p.replaceIPv4(ctx, companyID, out)
	if err != nil {
		return "", err
	}
	out, err = p.replaceIPv6(ctx, companyID, out)
	if err != nil {
		return "", err
	}
	out, err = p.replaceRegexKind(ctx, companyID, out, emailRe, domaidiag.KindClient)
	if err != nil {
		return "", err
	}
	out, err = p.replaceRegexKind(ctx, companyID, out, streetRe, domaidiag.KindAddress)
	if err != nil {
		return "", err
	}
	out, err = p.replaceStructuredFields(ctx, companyID, out)
	if err != nil {
		return "", err
	}
	return out, nil
}

func (p *Pseudonymizer) replaceRegexKind(
	ctx context.Context, companyID, text string, re *regexp.Regexp, kind domaidiag.EntityKind,
) (string, error) {
	var firstErr error
	out := re.ReplaceAllStringFunc(text, func(match string) string {
		if firstErr != nil || aliasTokenRe.MatchString(match) {
			return match
		}
		alias, err := p.Pseudonymize(ctx, companyID, kind, match)
		if err != nil {
			firstErr = err
			return "[omitido]"
		}
		return alias
	})
	return out, firstErr
}

func (p *Pseudonymizer) replaceIPv4(ctx context.Context, companyID, text string) (string, error) {
	var firstErr error
	out := ipv4Re.ReplaceAllStringFunc(text, func(match string) string {
		if firstErr != nil {
			return match
		}
		addr, err := netip.ParseAddr(match)
		if err != nil || !addr.Is4() {
			return match
		}
		alias, err := p.Pseudonymize(ctx, companyID, domaidiag.KindIP, addr.String())
		if err != nil {
			firstErr = err
			return "[omitido]"
		}
		return alias
	})
	return out, firstErr
}

func (p *Pseudonymizer) replaceIPv6(ctx context.Context, companyID, text string) (string, error) {
	var firstErr error
	out := ipv6Re.ReplaceAllStringFunc(text, func(match string) string {
		if firstErr != nil || looksLikeClock(match) {
			return match
		}
		addr, err := netip.ParseAddr(match)
		if err != nil || !addr.Is6() {
			return match
		}
		alias, err := p.Pseudonymize(ctx, companyID, domaidiag.KindIP, addr.String())
		if err != nil {
			firstErr = err
			return "[omitido]"
		}
		return alias
	})
	return out, firstErr
}

func looksLikeClock(s string) bool {
	if len(s) != 8 || s[2] != ':' || s[5] != ':' {
		return false
	}
	for i, ch := range s {
		if i == 2 || i == 5 {
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func (p *Pseudonymizer) replaceStructuredFields(ctx context.Context, companyID, text string) (string, error) {
	out, err := p.replacePPPAngleLogins(ctx, companyID, text)
	if err != nil {
		return "", err
	}
	out, err = p.replacePPPLogUsers(ctx, companyID, out)
	if err != nil {
		return "", err
	}
	out, err = p.replaceAssignKeyVals(ctx, companyID, out)
	if err != nil {
		return "", err
	}
	return p.replaceColonKeyVals(ctx, companyID, out)
}

func (p *Pseudonymizer) replacePPPAngleLogins(ctx context.Context, companyID, text string) (string, error) {
	var firstErr error
	out := pppAngleLoginRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := pppAngleLoginRe.FindStringSubmatch(match)
		if len(sub) != 2 || firstErr != nil || aliasTokenRe.MatchString(sub[1]) {
			return match
		}
		alias, err := p.Pseudonymize(ctx, companyID, domaidiag.KindClient, sub[1])
		if err != nil {
			firstErr = err
			return "<pppoe-[omitido]>"
		}
		return "<pppoe-" + alias + ">"
	})
	return out, firstErr
}

func (p *Pseudonymizer) replacePPPLogUsers(ctx context.Context, companyID, text string) (string, error) {
	var firstErr error
	out := pppLogUserRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := pppLogUserRe.FindStringSubmatch(match)
		if len(sub) != 3 || firstErr != nil || aliasTokenRe.MatchString(sub[2]) {
			return match
		}
		alias, err := p.Pseudonymize(ctx, companyID, domaidiag.KindClient, sub[2])
		if err != nil {
			firstErr = err
			return sub[1] + " [omitido]"
		}
		return sub[1] + " " + alias
	})
	return out, firstErr
}

func (p *Pseudonymizer) replaceAssignKeyVals(ctx context.Context, companyID, text string) (string, error) {
	var firstErr error
	out := assignKeyValRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := assignKeyValRe.FindStringSubmatch(match)
		if len(sub) != 3 || firstErr != nil {
			return match
		}
		val := strings.Trim(sub[2], `"`)
		if val == "" || val == "[omitido]" || aliasTokenRe.MatchString(val) {
			return match
		}
		alias, err := p.Pseudonymize(ctx, companyID, kindForKey(sub[1]), val)
		if err != nil {
			firstErr = err
			return sub[1] + "=[omitido]"
		}
		return sub[1] + "=" + alias
	})
	return out, firstErr
}

func (p *Pseudonymizer) replaceColonKeyVals(ctx context.Context, companyID, text string) (string, error) {
	var firstErr error
	out := colonKeyValRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := colonKeyValRe.FindStringSubmatch(match)
		if len(sub) != 3 || firstErr != nil {
			return match
		}
		val := strings.TrimSpace(strings.Trim(sub[2], `"`))
		if val == "" || val == "[omitido]" || aliasTokenRe.MatchString(val) {
			return match
		}
		key := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sub[1]), ":"))
		alias, err := p.Pseudonymize(ctx, companyID, kindForKey(key), val)
		if err != nil {
			firstErr = err
			return sub[1] + "[omitido]"
		}
		return sub[1] + alias
	})
	return out, firstErr
}

func kindForKey(key string) domaidiag.EntityKind {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "serial", "serial-number":
		return domaidiag.KindSerial
	case "endereco":
		return domaidiag.KindAddress
	case "identity", "devicename", "device name", "hostname", "host":
		return domaidiag.KindDevice
	case "caller-id":
		return domaidiag.KindMAC
	default:
		return domaidiag.KindClient
	}
}

// Unmask reverses company pseudonyms strictly on the technician's local PC
// while the user session is authenticated.
func (p *Pseudonymizer) Unmask(
	ctx context.Context, session domaidiag.SessionContext, text string,
) (string, domaidiag.Code) {
	if code := domaidiag.AuthorizeUnmask(session); code != domaidiag.CodeOK {
		return "", code
	}
	var resolveErr error
	out := aliasTokenRe.ReplaceAllStringFunc(text, func(token string) string {
		if resolveErr != nil {
			return token
		}
		realVal, ok, err := p.store.Resolve(ctx, session.CompanyID, token)
		if err != nil {
			resolveErr = err
			return token
		}
		if !ok {
			return token
		}
		return realVal
	})
	if resolveErr != nil {
		return "", domaidiag.CodeVaultUnavailable
	}
	return out, domaidiag.CodeOK
}
