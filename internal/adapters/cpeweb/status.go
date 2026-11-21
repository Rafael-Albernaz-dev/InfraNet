package cpeweb

import (
	"context"
	"io"
	"net"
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
	base *url.URL
	http *http.Client
}

var (
	airUserField  = regexp.MustCompile(`(?i)\bname\s*=\s*["']?username["'\s>]`)
	passwordField = regexp.MustCompile(`(?i)\bname\s*=\s*["']?password["'\s>]`)
	womFormField  = regexp.MustCompile(`(?i)\bname\s*=\s*["']?formNumber["'\s>]`)
)

func Read(ctx context.Context, address, user, password string, guard func() equipment.Code) (*equipment.RadioReading, equipment.Code) {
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
	transport := &http.Transport{DialContext: (&net.Dialer{}).DialContext}
	defer transport.CloseIdleConnections()
	host := ip.String()
	if ip.Is6() {
		host = "[" + host + "]"
	}
	c := client{
		base: &url.URL{Scheme: "http", Host: host},
		http: &http.Client{Transport: transport, Jar: jar, CheckRedirect: stopRedirect},
	}
	started := time.Now()
	loginPath := c.discoverLogin(ctx)
	if loginPath == "" {
		return nil, webReadCode(ctx, equipment.RadioCodeUnsupported)
	}
	if code := guard(); code != equipment.OK {
		return nil, code
	}
	reading, code := c.readStatus(ctx, loginPath, user, password, guard)
	if code != equipment.OK {
		return nil, webReadCode(ctx, code)
	}
	if code = guard(); code != equipment.OK {
		return nil, code
	}
	reading.Source = equipment.CPESourceWeb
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
		return airLogin
	}
	// ignored: only the returned login form identifies this firmware.
	_, body, ok = c.request(ctx, womPage+"?formNumber=200", nil)
	if ok && womFormField.Match(body) && passwordField.Match(body) {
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
	return "80"
}

func (c client) readStatus(ctx context.Context, loginPath, user, password string,
	guard func() equipment.Code) (*equipment.RadioReading, equipment.Code) {
	if loginPath == womPage {
		form := url.Values{"formNumber": {"201"}, "user": {user}, "password": {password},
			"langInterface": {"0"}, "btnSubmit": {"Enviar"}}
		if code := guard(); code != equipment.OK {
			return nil, code
		}
		// ignored: login is verified by the authenticated status GET.
		if _, _, ok := c.request(ctx, womPage, form); !ok {
			return nil, equipment.Unavailable
		}
		// ignored: redirected status has no body and fails parsing.
		_, body, ok := c.request(ctx, womPage, nil)
		if !ok {
			return nil, equipment.Unavailable
		}
		return parseWOM(body)
	}
	if code := guard(); code != equipment.OK {
		return nil, code
	}
	form := url.Values{"username": {user}, "password": {password}, "uri": {"/index.cgi"}}
	// ignored: the login result is signaled by a same-origin redirect.
	location, _, ok := c.request(ctx, airLogin, form)
	if !ok || !c.sameOrigin(location) {
		return nil, equipment.Unavailable
	}
	if location.Path != "/index.cgi" {
		return nil, equipment.RadioCodeRemoteAuthFailed
	}
	// ignored: only successful session activation is required here.
	if next, _, ok := c.request(ctx, "/index.cgi", nil); !ok || next != nil {
		return nil, equipment.Unavailable
	}
	// ignored: redirected status has no body and fails parsing.
	_, body, ok := c.request(ctx, airStatus, nil)
	if !ok {
		return nil, equipment.Unavailable
	}
	return parseAirOS(body)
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
	res, err := c.http.Do(req)
	if err != nil {
		return nil, nil, false
	}
	defer res.Body.Close()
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
