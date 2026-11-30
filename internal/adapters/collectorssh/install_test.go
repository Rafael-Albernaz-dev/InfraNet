package collectorssh

import (
	"slices"
	"testing"
)

func TestPackageTransferReportsBytesUntilRemoteConfirmsCompletion(t *testing.T) {
	var observed []int
	transfer := packageTransfer{total: 1000, report: func(percent int) {
		observed = append(observed, percent)
	}}
	for _, size := range []int{9, 1, 450, 540} {
		if n, err := transfer.Write(make([]byte, size)); n != size || err != nil {
			t.Fatalf("accepted %d/%d bytes: %v", n, size, err)
		}
	}
	if !slices.Equal(observed, []int{1, 46, 99}) {
		t.Fatalf("transfer updates: %v", observed)
	}
}
