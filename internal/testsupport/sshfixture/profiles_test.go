package sshfixture

import (
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
)

func TestV6SlowDefaultCommandDelays(t *testing.T) {
	cases := []struct {
		name    string
		command string
		want    time.Duration
	}{
		{"radius", pppoeparse.PDRadiusCommand, 470 * time.Millisecond},
		{"addresses", "/ip address print detail without-paging where dynamic=no", 160 * time.Millisecond},
		{"services", deviceparse.ConcServicesCommand, 1100 * time.Millisecond},
		{"identity", deviceparse.IdentityCommand, 0},
	}
	for _, tc := range cases {
		if got := defaultV6SlowDelay(tc.command); got != tc.want {
			t.Fatalf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestStartRejectsUnknownProfile(t *testing.T) {
	if _, err := Start(Config{Profile: "unknown-profile"}); err == nil {
		t.Fatal("expected error for unknown profile")
	}
}
