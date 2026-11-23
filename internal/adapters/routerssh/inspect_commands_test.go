package routerssh

import (
	"regexp"
	"testing"
)

func TestInspectCommandCatalogIsReadOnly(t *testing.T) {
	writes := regexp.MustCompile(`(?i)(?:^|[ /:;{}])(set|add|remove|reboot|export|enable|disable)(?:$|[ /:;{}])`)
	for _, name := range InspectProbeNames() {
		if command := inspectCommands[name]; command == "" || writes.MatchString(command) {
			t.Errorf("probe %s has a blank or mutating command", name)
		}
	}
}
