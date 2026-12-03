package aidiag

import (
	"regexp"
	"strings"
)

const redactedSecret = "[segredo omitido]"

const secretKeyPattern = `(?:trap-|shared-|chap-|pap-|radius-|ssh-|host-|api-|auth-|access-|refresh-|master-|vault-|recovery-|invite-)?` +
	`(?:secret|password|passwd|pwd|senha|credencial|credential|community|psk|wpa2?-pre-shared-key|` +
	`private[-_]?key|passphrase|token|convite|invite(?:[-_]?code)?|recovery(?:[-_]?code)?|` +
	`codigo[-_]?recuperacao|c[oó]digo\s+de\s+recupera[çc][aã]o|wrapped[-_]?key|sealed[-_]?value|vault[-_]?key)`

var (
	pemBlockRe = regexp.MustCompile(`(?s)-----BEGIN [^-]*-----.*?-----END [^-]*-----`)
	pemStartRe = regexp.MustCompile(`(?im)^[^\r\n]*-----BEGIN [^\r\n]*$`)
	sshKeyRe   = regexp.MustCompile(
		`(?i)\b(?:ssh-(?:ed25519|rsa|dss)|ecdsa-sha2-nistp(?:256|384|521)|sk-ssh-[a-z0-9@.-]+)` +
			`\s+AAAA[0-9A-Za-z+/=]+(?:[ \t]+[^\s\r\n"']+)?`,
	)
	bearerRe     = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	knownTokenRe = regexp.MustCompile(`\b(?:sk-ant-[A-Za-z0-9_-]{8,}|sk-[A-Za-z0-9_-]{16,}|AIza[0-9A-Za-z_-]{16,}|ghp_[A-Za-z0-9]{16,})`)
	jsonSecretRe = regexp.MustCompile(`(?i)("` + secretKeyPattern + `"\s*:\s*)"(?:\\.|[^"\\])*"`)
	kvSecretRe   = regexp.MustCompile(
		`(?i)\b(` + secretKeyPattern + `)\b(\s*[:=]\s*)(?:"(?:\\.|[^"\\])*"|'[^'\r\n]*'|[^\s,;\r\n\]}]+)`,
	)
	secretFieldRe = regexp.MustCompile(`(?i)^` + secretKeyPattern + `$`)
)

// FilterSecrets removes passwords, credentials, SSH/private keys, PPPoE secrets,
// recovery/invite codes, tokens, and vault material without altering real network identifiers.
func FilterSecrets(text string) string {
	if text == "" {
		return ""
	}
	out := pemBlockRe.ReplaceAllString(text, redactedSecret)
	out = pemStartRe.ReplaceAllString(out, redactedSecret)
	out = sshKeyRe.ReplaceAllString(out, redactedSecret)
	out = bearerRe.ReplaceAllString(out, "Bearer "+redactedSecret)
	out = knownTokenRe.ReplaceAllString(out, redactedSecret)
	out = jsonSecretRe.ReplaceAllString(out, `${1}"`+redactedSecret+`"`)
	out = kvSecretRe.ReplaceAllString(out, `${1}${2}`+redactedSecret)
	return out
}

func isSecretFieldKey(key string) bool {
	return secretFieldRe.MatchString(strings.TrimSpace(key))
}

func filterCountsMap(counts map[string]int) map[string]int {
	if len(counts) == 0 {
		return counts
	}
	out := make(map[string]int, len(counts))
	for k, v := range counts {
		if !isSecretFieldKey(k) {
			out[k] = v
		}
	}
	return out
}
