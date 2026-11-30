package access

import (
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const inviteHeading = "InfraNet · convite"
const inviteSeparator = " · "
const inviteValidUntil = "até "
const inviteFingerprint = "SHA256:"

// InviteTicket is the portable information needed to redeem a collector invitation.
type InviteTicket struct {
	Company string
	Host    string
	Port    uint16
	HostKey string
	User    string
	Code    string
	Expires time.Time
}

func FormatInviteTicket(ticket InviteTicket) string {
	host := ticket.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	server := host + ":" + strconv.FormatUint(uint64(ticket.Port), 10)
	return strings.Join([]string{
		inviteHeading,
		ticket.Company + inviteSeparator + server,
		ticket.HostKey,
		ticket.User + inviteSeparator + ticket.Code,
		inviteValidUntil + ticket.Expires.UTC().Format(time.RFC3339),
		"",
	}, "\n")
}

func ParseInviteTicket(raw string) (InviteTicket, Code) {
	if len(raw) > 4096 {
		return InviteTicket{}, Invalid
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n")), "\n")
	if len(lines) != 5 || lines[0] != inviteHeading {
		return InviteTicket{}, Invalid
	}
	company, server, serverOK := splitInviteField(lines[1])
	user, code, userOK := splitInviteField(lines[3])
	expiry, expiryOK := strings.CutPrefix(lines[4], inviteValidUntil)
	if !serverOK || !userOK || !expiryOK || !ValidName(company) || !ValidName(user) {
		return InviteTicket{}, Invalid
	}
	host, port := parseInviteServer(server)
	expires, expiresErr := time.Parse(time.RFC3339, expiry)
	if port == 0 || expiresErr != nil || expires.IsZero() {
		return InviteTicket{}, Invalid
	}
	if !validInviteFingerprint(lines[2]) || !validInviteCode(code) {
		return InviteTicket{}, Invalid
	}
	return InviteTicket{
		Company: company, Host: host, Port: port, HostKey: lines[2],
		User: user, Code: code, Expires: expires,
	}, OK
}

func splitInviteField(line string) (string, string, bool) {
	i := strings.LastIndex(line, inviteSeparator)
	if i < 0 {
		return "", "", false
	}
	return line[:i], line[i+len(inviteSeparator):], true
}

func parseInviteServer(server string) (string, uint16) {
	i := strings.LastIndexByte(server, ':')
	if i < 1 {
		return "", 0
	}
	host := server[:i]
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Is6() || ip.Zone() != "" {
			return "", 0
		}
	} else if len(host) == 0 || len(host) > 253 || !inviteAlphaNumeric(host[0]) || !inviteCharacters(host, ".-") {
		return "", 0
	}
	port, err := strconv.ParseUint(server[i+1:], 10, 16)
	if err != nil {
		return "", 0
	}
	return host, uint16(port)
}

func inviteAlphaNumeric(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9')
}

func inviteCharacters(value, extra string) bool {
	for i := 0; i < len(value); i++ {
		if !inviteAlphaNumeric(value[i]) && !strings.ContainsRune(extra, rune(value[i])) {
			return false
		}
	}
	return true
}

func validInviteFingerprint(fingerprint string) bool {
	digest, ok := strings.CutPrefix(fingerprint, inviteFingerprint)
	return ok && len(digest) >= 4 && len(digest) <= 43 && len(digest)%4 != 1 && inviteCharacters(digest, "+/")
}

func validInviteCode(value string) bool {
	return len(value) > 0 && len(value) <= 128 && inviteCharacters(value, "-")
}
