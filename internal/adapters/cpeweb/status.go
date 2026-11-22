package cpeweb

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

const (
	airLogin         = "/login.cgi"
	airStatus        = "/status.cgi"
	womPage          = "/cgi-bin/firmware.cgi"
	maxResponseBytes = 128 * 1024
)

type client struct {
	base  *url.URL
	http  *http.Client
	trace *Attempt
}

var (
	airUserField  = regexp.MustCompile(`(?i)\bname\s*=\s*["']?username["'\s>]`)
	passwordField = regexp.MustCompile(`(?i)\bname\s*=\s*["']?password["'\s>]`)
	womFormField  = regexp.MustCompile(`(?i)\bname\s*=\s*["']?formNumber["'\s>]`)
)

// Attempt contains only codes and counters suitable for the service journal.
type Attempt struct {
	Port              int
	HTTPSProbe, Form  string
	Login, Parse      equipment.Code
	HTTPStatus, Bytes int
}

func Read(ctx context.Context, address, user, password string, guard func() equipment.Code,
	attempt *Attempt) (*equipment.RadioReading, equipment.Code) {
	ip, err := netip.ParseAddr(address)
	if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
		return nil, equipment.Invalid
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, equipment.Unavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	started := time.Now()
	// A CPE presents a self-signed certificate. This probe uses no credentials.
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	base, probe := webOrigin(ctx, ip, tlsConfig, attempt)
	if base == nil {
		return nil, webReadCode(ctx, equipment.Unavailable)
	}
	if probe != nil {
		defer probe.Close()
	}
	transport := webTransport(tlsConfig, probe)
	defer transport.CloseIdleConnections()
	c := client{base: base, trace: attempt,
		http: &http.Client{Transport: transport, Jar: jar, CheckRedirect: stopRedirect}}
	loginPath := c.discoverLogin(ctx)
	if loginPath == "" {
		return nil, webReadCode(ctx, equipment.RadioCodeUnsupported)
	}
	reading, code := c.readStatus(ctx, loginPath, user, password, guard)
	if code != equipment.OK {
		return nil, webReadCode(ctx, code)
	}
	if code = guard(); code != equipment.OK {
		return nil, code
	}
	reading.Source = equipment.CPESourceWeb
	if base.Scheme == "https" {
		reading.Source = equipment.CPESourceWebHTTPS
	}
	reading.CommandSeconds = time.Since(started).Seconds()
	return reading, equipment.OK
}

func webReadCode(ctx context.Context, code equipment.Code) equipment.Code {
	if ctx.Err() == context.DeadlineExceeded {
		return equipment.RadioCodeCPEWebDeadline
	}
	return code
}

func stopRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func (c client) discoverLogin(ctx context.Context) string {
	// ignored: a redirect isn't a login form. Only a response body is used here.
	_, body, ok := c.request(ctx, airLogin, nil)
	if ok && airUserField.Match(body) && passwordField.Match(body) {
		c.trace.Form = "airos"
		return airLogin
	}
	// ignored: only the returned login form identifies this firmware.
	_, body, ok = c.request(ctx, womPage+"?formNumber=200", nil)
	if ok && womFormField.Match(body) && passwordField.Match(body) {
		c.trace.Form = "wom"
		return womPage
	}
	return ""
}

func (c client) sameOrigin(next *url.URL) bool {
	return next != nil && next.User == nil && next.Scheme == c.base.Scheme &&
		next.Hostname() == c.base.Hostname() && httpPort(next) == httpPort(c.base)
}

func httpPort(endpoint *url.URL) string {
	if port := endpoint.Port(); port != "" {
		return port
	}
	if endpoint.Scheme == "https" {
		return "443"
	}
	return "80"
}

func (c client) readStatus(ctx context.Context, loginPath, user, password string,
	guard func() equipment.Code) (*equipment.RadioReading, equipment.Code) {
	if code := guard(); code != equipment.OK {
		return nil, code
	}
	statusPath, parse := airStatus, parseAirOS
	form := url.Values{"username": {user}, "password": {password}, "uri": {"/index.cgi"}}
	if loginPath == womPage {
		statusPath, parse = womPage, parseWOM
		form = url.Values{"formNumber": {"201"}, "user": {user}, "password": {password},
			"langInterface": {"0"}, "btnSubmit": {"Enviar"}}
	}
	c.trace.Login = c.login(ctx, loginPath, form)
	if c.trace.Login != equipment.OK {
		return nil, c.trace.Login
	}
	// ignored: parsing is allowed only for a direct status response.
	next, body, ok := c.request(ctx, statusPath, nil)
	c.trace.Bytes = len(body)
	if !ok || next != nil {
		c.trace.Parse = equipment.Unavailable
		return nil, c.trace.Parse
	}
	reading, code := parse(body)
	c.trace.Parse = code
	return reading, code
}

func (c client) login(ctx context.Context, path string, form url.Values) equipment.Code {
	// ignored: the login response body is not needed to authorize the status GET.
	location, _, ok := c.request(ctx, path, form)
	if c.trace.HTTPStatus == http.StatusUnauthorized || c.trace.HTTPStatus == http.StatusForbidden {
		return equipment.RadioCodeRemoteAuthFailed
	}
	if !ok || (location != nil && !c.sameOrigin(location)) {
		return equipment.Unavailable
	}
	if path == airLogin && (location == nil || location.Path != "/index.cgi") {
		return equipment.RadioCodeRemoteAuthFailed
	}
	return equipment.OK
}

func (c client) request(ctx context.Context, path string, form url.Values) (*url.URL, []byte, bool) {
	endpoint, err := c.base.Parse(path)
	if err != nil || !c.sameOrigin(endpoint) {
		return nil, nil, false
	}
	method := http.MethodGet
	var data io.Reader
	if form != nil {
		method, data = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), data)
	if err != nil {
		return nil, nil, false
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", c.base.String())
		req.Header.Set("Referer", endpoint.String())
	}
	c.trace.HTTPStatus = 0
	res, err := c.http.Do(req)
	if err != nil {
		return nil, nil, false
	}
	defer res.Body.Close()
	c.trace.HTTPStatus = res.StatusCode
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		location, err := res.Location()
		return location, nil, err == nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil, false
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	return nil, body, err == nil && len(body) <= maxResponseBytes
}
