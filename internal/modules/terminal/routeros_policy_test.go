package terminal

import "testing"

func TestAgentRouterOSAllowsReadOnlyPathsAcrossMenus(t *testing.T) {
	for _, command := range []string{
		"/system routerboard print", "/ip service print detail",
		"/queue simple print where name=queue-1", "/interface wifi radio monitor wifi1 once",
	} {
		if !AgentAllowed(RouterOS, command) {
			t.Errorf("read rejected: %q", command)
		}
	}
}

func TestAgentRouterOSBlocksSensitiveMenusAndModifiers(t *testing.T) {
	for _, path := range sensitiveRouterOSMenus {
		for _, suffix := range []string{" print", " detail print"} {
			if AgentAllowed(RouterOS, path+suffix) {
				t.Errorf("sensitive path accepted: %q", path+suffix)
			}
		}
	}
	for _, command := range []string{
		"/ppp sec print", "/us print", "/sys scr en print", "/interface wireless sec print",
		"/interface wifi sec monitor wifi1 once", "/ip service print follow",
		"/ip service print file=data", "/ip service print where file=data", "/ip service export",
		"/ip service monitor ssh once", "/interface ethernet monitor ether1",
	} {
		if AgentAllowed(RouterOS, command) {
			t.Errorf("unsafe input accepted: %q", command)
		}
	}
}
