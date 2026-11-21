package deviceparse

import (
	"strings"
	"testing"
)

func TestDeviceLogHistoryAndIncrementalReadsHaveDifferentBounds(t *testing.T) {
	for _, test := range []struct {
		cursor uint64
		bound  string
	}{
		{0, `($ppEmit>=100) do={:set ppLim "true"; :set ppDone true}`},
		{42, `($ppEmit>=300) do={:set ppLim "true"; :set ppDone true}`},
	} {
		command := DeviceLogCommand(test.cursor)
		if !strings.Contains(command, test.bound) || !strings.Contains(command, "<=60000") {
			t.Errorf("cursor %d must bound rows and bytes and signal a cut", test.cursor)
		}
	}
}
