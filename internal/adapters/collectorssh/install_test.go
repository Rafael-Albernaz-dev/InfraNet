package collectorssh

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"strings"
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

func TestStageRejectsBytesThatDoNotMatchBundleManifest(t *testing.T) {
	const approved = "approved fixture"
	sum := sha256.Sum256([]byte(approved))
	expected := hex.EncodeToString(sum[:])
	upload := func(stream io.Reader) error {
		_, err := io.Copy(io.Discard, stream)
		return err
	}
	if err := uploadVerifiedBundle(strings.NewReader(approved), expected, upload); err != nil {
		t.Fatalf("approved bytes rejected: %v", err)
	}
	if err := uploadVerifiedBundle(strings.NewReader("different fixture"), expected, upload); err == nil {
		t.Fatal("staging authorized a stream with a mismatched digest")
	}
}
