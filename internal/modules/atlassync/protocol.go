package atlassync

import (
	"infradesktop/internal/modules/equipment"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	EnrollCollectorActive equipment.Code = "COLLECTOR_ACTIVE"
	EnrollRateLimited     equipment.Code = "ENROLL_RATE_LIMITED"
	EnrollUnreachable     equipment.Code = "ENROLL_UNREACHABLE"
	EnrollHTTPBudget                     = 15 * time.Second
)

type ReactionKind string

const (
	ReactNext  ReactionKind = "NEXT"
	ReactRetry ReactionKind = "RETRY"
	ReactDrop  ReactionKind = "DROP"
	ReactStop  ReactionKind = "STOP"
)

type Reaction struct {
	Kind  ReactionKind
	After time.Duration
	State string
}

const (
	defaultNextCall  = 10 * time.Second
	maxNextCall      = 300 * time.Second
	defaultLimitWait = 60 * time.Second
	maxLimitWait     = time.Hour
	maxBackoffWait   = 5 * time.Minute
)

func SigningInput(method, path, keyID, timestamp, nonce, contentSHA256 string) []byte {
	return []byte("ATLAS-REDE-V1\n" + method + "\n" + path + "\n" + keyID + "\n" + timestamp + "\n" + nonce + "\n" + contentSHA256)
}

func EnrollProofInput(inviteSHA256Hex, publicKeyB64 string) []byte {
	return []byte("ATLAS-REDE-ENROLL-V1\n" + inviteSHA256Hex + "\n" + publicKeyB64)
}

func ClassifyResponse(status int, retryAfter string, nextCallAfterS int, attempt int) Reaction {
	switch status {
	case 200:
		return Reaction{Kind: ReactNext, After: clampNextCall(nextCallAfterS), State: "OK"}
	case 400, 413, 422:
		return Reaction{Kind: ReactDrop, After: defaultNextCall, State: "ERRO_CONTRATO"}
	case 426:
		return Reaction{Kind: ReactStop, After: 0, State: "VERSAO"}
	case 403:
		return Reaction{Kind: ReactStop, After: 0, State: "REVOGADO"}
	case 401:
		return Reaction{Kind: ReactRetry, After: retryBackoff(attempt), State: "AUTENTICACAO"}
	case 409:
		return Reaction{Kind: ReactRetry, After: defaultNextCall, State: "REPLAY"}
	case 429:
		return Reaction{Kind: ReactRetry, After: parseRetryAfter(retryAfter), State: "LIMITE"}
	default:
		return Reaction{Kind: ReactRetry, After: retryBackoff(attempt), State: "ATLAS_FORA"}
	}
}

func clampNextCall(sec int) time.Duration {
	if sec <= 0 {
		return defaultNextCall
	}
	d := time.Duration(sec) * time.Second
	if d > maxNextCall {
		return maxNextCall
	}
	return d
}

func parseRetryAfter(raw string) time.Duration {
	sec, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || sec <= 0 {
		return defaultLimitWait
	}
	d := time.Duration(sec) * time.Second
	if d > maxLimitWait {
		return maxLimitWait
	}
	return d
}

func retryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := defaultNextCall
	for i := 1; i < attempt && d < maxBackoffWait; i++ {
		d *= 2
		if d > maxBackoffWait {
			return maxBackoffWait
		}
	}
	return d
}

// ValidateEndpoint allows https everywhere and http only on loopback (127.0.0.1 / ::1).
func ValidateEndpoint(raw string) (string, bool) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", false
	}
	if strings.HasPrefix(trimmed, "https://") {
		host := endpointHost(trimmed[len("https://"):])
		return trimmed, host != ""
	}
	if strings.HasPrefix(trimmed, "http://") {
		host := endpointHost(trimmed[len("http://"):])
		return trimmed, isLoopbackHost(host)
	}
	return "", false
}

func endpointHost(rest string) string {
	authority := rest
	if idx := strings.IndexByte(authority, '/'); idx >= 0 {
		authority = authority[:idx]
	}
	if authority == "" || strings.Contains(authority, "@") {
		return ""
	}
	if strings.HasPrefix(authority, "[") {
		end := strings.IndexByte(authority, ']')
		if end <= 1 {
			return ""
		}
		return authority[1:end]
	}
	if idx := strings.IndexByte(authority, ':'); idx >= 0 {
		return authority[:idx]
	}
	return authority
}

func isLoopbackHost(host string) bool {
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

type SessionDiffInput struct {
	ConcentratorID string
	Previous       []equipment.PPRow
	Current        []equipment.PPRow
	ObservedAt     string
	Links          []equipment.RadioLink
	Reasons        map[string]string
	Hash           Hasher
}

func BuildSessionChanges(in SessionDiffInput) []SessionChange {
	if in.Hash == nil || in.ConcentratorID == "" {
		return nil
	}
	obsAt := in.ObservedAt
	if ptr := normalizeTimestampPtr(obsAt); ptr != nil {
		obsAt = *ptr
	}
	prevMap := indexRowStates(in.Previous)
	currMap := indexRowStates(in.Current)
	linkMap := indexRadioLinks(in.Links)
	var changes []SessionChange
	for login, currRow := range currMap {
		prevRow, hadPrev := prevMap[login]
		prevOnline := hadPrev && isRowOnline(prevRow)
		currOnline := isRowOnline(currRow)
		if !prevOnline && currOnline {
			changes = append(changes, makeSessionChange(in, login, SessionChangeUp, currRow, obsAt, linkMap))
		} else if prevOnline && !currOnline {
			changes = append(changes, makeSessionChange(in, login, SessionChangeDown, currRow, obsAt, linkMap))
		}
	}
	for login, prevRow := range prevMap {
		// ignored: only presence in currMap is needed to detect drops.
		if _, exists := currMap[login]; !exists && isRowOnline(prevRow) {
			changes = append(changes, makeSessionChange(in, login, SessionChangeDown, prevRow, obsAt, linkMap))
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].At != changes[j].At {
			return changes[i].At < changes[j].At
		}
		return changes[i].ChangeID < changes[j].ChangeID
	})
	return changes
}

func indexRowStates(rows []equipment.PPRow) map[string]equipment.PPRow {
	out := make(map[string]equipment.PPRow, len(rows))
	for _, r := range rows {
		if strings.TrimSpace(r.Login) == "" {
			continue
		}
		out[r.Login] = r
	}
	return out
}

func isRowOnline(row equipment.PPRow) bool {
	st := strings.ToUpper(strings.TrimSpace(row.State))
	return st == "" || st == string(SessionOnline)
}

func makeSessionChange(
	in SessionDiffInput, login string, kind SessionChangeKind, row equipment.PPRow, obsAt string,
	linkMap map[string]equipment.RadioLink,
) SessionChange {
	at := obsAt
	if kind == SessionChangeDown {
		if ptr := normalizeTimestampPtr(row.AbsentStart); ptr != nil {
			at = *ptr
		}
	}
	var reason, ipAddr, callerID, cpeMAC, apID *string
	if kind == SessionChangeDown {
		if r := strings.TrimSpace(in.Reasons[login]); r != "" {
			reason = &r
		}
	} else {
		ipAddr = nonEmptyPtr(row.Address)
	}
	callerID = nonEmptyPtr(row.Caller)
	if link, ok := linkMap[sessionLinkKey(in.ConcentratorID, login)]; ok {
		if mac := NormalizeMAC(link.MAC); mac != "" {
			cpeMAC = &mac
		}
		apID = nonEmptyPtr(link.AP)
	}
	idSeed := in.ConcentratorID + "|" + login + "|" + string(kind) + "|" + at
	return SessionChange{
		ChangeID:       in.Hash(idSeed),
		Login:          login,
		ConcentratorID: in.ConcentratorID,
		Change:         kind,
		At:             at,
		Reason:         reason,
		IPAddress:      ipAddr,
		CallerID:       callerID,
		CPEMAC:         cpeMAC,
		APID:           apID,
		ObservedAt:     obsAt,
	}
}
