package ipc

import (
	"context"
	"testing"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestDeviceLogClientPreservesUnsupportedSSHAuthMethod(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	code := equipment.RadioCodeSSHAuthMethodUnsupported
	AttachDeviceLog(fx.server, fx.store, &stubLogReader{code: code})

	res := fx.uiClient.Call(context.Background(), Request{
		Op:                 "log.read",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{DeviceID: fx.concID},
	})
	if res.Code != foundation.Code(code) || res.Data != nil {
		t.Fatalf("log.read must return %s without data, got %s (data=%t)", code, res.Code, res.Data != nil)
	}
}
