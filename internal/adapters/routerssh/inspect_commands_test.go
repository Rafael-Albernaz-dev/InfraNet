package routerssh

import (
	"regexp"
	"testing"
)

func TestInspectCommandCatalogIsReadOnly(t *testing.T) {
	writes := regexp.MustCompile(`(?i)(?:^|[ /:;{}])(set|add|remove|reboot|export|enable|disable)(?:$|[ /:;{}])`)
	for _, name := range InspectProbeNames() {
		// ignored: the catalog check uses the command in either sampling mode.
		command, _ := inspectCommand(name)
		if command == "" || writes.MatchString(command) {
			t.Errorf("probe %s has a blank or mutating command", name)
		}
	}
}
