package cpeweb

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestAirOSAuthenticatesOnceAndReadsStatusOnTheSameHost(t *testing.T) {
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == airLogin:
			if r.FormValue("password") != "example-only" {
				http.Error(w, "bad credential", http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "AIROS_TEST", Value: "fixture"})
			http.Redirect(w, r, "/index.cgi", http.StatusFound)
		case r.URL.Path == airStatus:
			if _, err := r.Cookie("AIROS_TEST"); err != nil {
				http.Error(w, "missing session", http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"host":{"devmodel":"LiteBeam M5","fwversion":"v6.0.4","netrole":"router"},` +
				`"wireless":{"frequency":"5805 MHz","txrate":"65","rxrate":"72.2","ccq":875}}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	reading, code := c.readStatus(t.Context(), airLogin, "reader", "example-only", allowRead)
	if code != equipment.OK || reading == nil || reading.NetworkMode != equipment.CPENetworkRouter ||
		len(reading.Metrics) != 4 || reading.Metrics[0].Value != 5805 || reading.Metrics[1].Value != 87.5 {
		t.Fatalf("reading=%+v code=%s", reading, code)
	}
	want := []string{"POST /login.cgi", "GET /status.cgi"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("requests=%v, want %v", calls, want)
	}
}

func TestWebReaderRejectsLoginRedirectToAnotherHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Redirect(w, r, "http://192.0.2.99/index.cgi", http.StatusTemporaryRedirect)
		}
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	reading, code := c.readStatus(t.Context(), airLogin, "reader", "example-only", allowRead)
	if reading != nil || code != equipment.Unavailable {
		t.Fatalf("cross-host redirect returned reading=%+v code=%s", reading, code)
	}
}

func TestWOMReadsFirmwareAndModeFromAuthenticatedStatus(t *testing.T) {
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPost && r.FormValue("formNumber") == "201" {
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "fixture"})
			return
		}
		if _, err := r.Cookie("SID"); err != nil {
			http.Error(w, "missing session", http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`<table><tr><td><script>document.write(lang.IndexPage.FirmwareVersion)</script></td><td><b>8.7b</b></td></tr>` +
			`<tr><td><script>document.write(lang.IndexPage.OpMode)</script></td><td>Cliente Provedor (WAN - Wireless)</td></tr></table>`))
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	reading, code := c.readStatus(t.Context(), womPage, "reader", "example-only", allowRead)
	if code != equipment.OK || reading == nil || reading.Version != "8.7b" || reading.NetworkMode != equipment.CPENetworkRouter {
		t.Fatalf("reading=%+v code=%s", reading, code)
	}
	if !reflect.DeepEqual(calls, []string{"POST /cgi-bin/firmware.cgi", "GET /cgi-bin/firmware.cgi"}) {
		t.Fatalf("unexpected requests=%v", calls)
	}
}

func testClient(t *testing.T, base string) client {
	t.Helper()
	endpoint, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return client{base: endpoint, trace: &Attempt{}, http: &http.Client{Jar: jar, CheckRedirect: stopRedirect}}
}

func allowRead() equipment.Code { return equipment.OK }

func TestAirOSStatusParsesCapturedFirmwareFormats(t *testing.T) {
	for _, fixture := range []struct {
		file           string
		frequency, ccq float64
	}{
		{"air-status-xw-6-0-4.json", 5120, 100},
		{"air-status-xw-6-3-24.json", 5215, 98.6},
	} {
		t.Run(fixture.file, func(t *testing.T) {
			body, err := os.ReadFile("testdata/" + fixture.file)
			if err != nil {
				t.Fatal(err)
			}
			reading, code := parseAirOS(body)
			if code != equipment.OK || reading == nil || reading.Model != "LiteBeam M5" || reading.NetworkMode != equipment.CPENetworkRouter {
				t.Fatalf("reading=%+v code=%s", reading, code)
			}
			metrics := map[string]float64{}
			for _, metric := range reading.Metrics {
				metrics[metric.Name] = metric.Value
			}
			if metrics["frequency"] != fixture.frequency || metrics["ccq"] != fixture.ccq ||
				metrics["rate_tx"] != 45 || reading.WirelessMAC != "02:00:5E:00:00:04" {
				t.Fatalf("captured metrics or interface were lost: %+v", reading)
			}
		})
	}
}
