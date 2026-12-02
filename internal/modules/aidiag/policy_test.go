package aidiag_test

import (
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
)

func TestClosedLiveCommandPolicyRejectsWritesAndSecrets(t *testing.T) {
	allowed := []string{
		"resource",
		"health",
		"interfaces",
		"ppp-active",
		"registration",
		"log",
		"/system resource print",
		"/system health print",
	}
	for _, cmd := range allowed {
		if _, ok := aidiag.ResolveLiveCommand(cmd); !ok {
			t.Errorf("expected %q to be allowed in closed list", cmd)
		}
	}
	blocked := []string{
		"",
		"/system reboot",
		"/ppp secret print",
		"/export",
		"/export hide-sensitive",
		"/user print",
		"/ip address add address=10.0.0.1/24 interface=ether1",
		"/system resource print; /system reboot",
		"/system identity set name=pwned",
		"/radius print",
	}
	for _, cmd := range blocked {
		if spec, ok := aidiag.ResolveLiveCommand(cmd); ok {
			t.Errorf("expected %q to be blocked, got %+v", cmd, spec)
		}
	}
}

func TestSessionAndUnmaskAuthorizationRules(t *testing.T) {
	tech := aidiag.SessionContext{
		Authenticated: true, UserName: "tec1", Role: access.RoleTechnician, CompanyID: "c1", LocalPC: true,
	}
	admin := aidiag.SessionContext{
		Authenticated: true, UserName: "adm1", Role: access.RoleAdmin, CompanyID: "c1", LocalPC: true,
	}
	if code := aidiag.AuthorizeSession(tech, "c1"); code != aidiag.CodeOK {
		t.Fatalf("technician same company: got %s", code)
	}
	if code := aidiag.AuthorizeSession(admin, "c1"); code != aidiag.CodeOK {
		t.Fatalf("admin same company: got %s", code)
	}
	if code := aidiag.AuthorizeSession(tech, "c2"); code != aidiag.CodeForbidden {
		t.Fatalf("technician other company: got %s, want FORBIDDEN", code)
	}
	unauth := tech
	unauth.Authenticated = false
	if code := aidiag.AuthorizeSession(unauth, "c1"); code != aidiag.CodeUnauthenticated {
		t.Fatalf("unauthenticated: got %s", code)
	}
	remote := tech
	remote.LocalPC = false
	if code := aidiag.AuthorizeUnmask(remote); code != aidiag.CodeForbidden {
		t.Fatalf("remote unmask: got %s, want FORBIDDEN", code)
	}
}

func TestRateLimiterEnforcesDeviceAndCompanyWindows(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	lim := aidiag.NewRateLimiter(aidiag.RateLimitConfig{
		PerDevicePerMinute:  2,
		PerCompanyPerMinute: 3,
		Window:              time.Minute,
	}, func() time.Time { return now })

	if ok, _ := lim.Allow("c1", "d1"); !ok {
		t.Fatal("1st d1 should pass")
	}
	if ok, _ := lim.Allow("c1", "d1"); !ok {
		t.Fatal("2nd d1 should pass")
	}
	if ok, reason := lim.Allow("c1", "d1"); ok || reason == "" {
		t.Fatalf("3rd d1 should hit device limit, got ok=%v reason=%q", ok, reason)
	}
	if ok, _ := lim.Allow("c1", "d2"); !ok {
		t.Fatal("1st d2 should pass within company limit")
	}
	if ok, reason := lim.Allow("c1", "d2"); ok || reason == "" {
		t.Fatalf("4th company call should hit company limit, got ok=%v reason=%q", ok, reason)
	}
	now = now.Add(61 * time.Second)
	if ok, _ := lim.Allow("c1", "d1"); !ok {
		t.Fatal("after window expires, d1 should pass again")
	}
}
