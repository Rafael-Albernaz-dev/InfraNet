//go:build windows

package presentation

import (
	"context"
	"errors"
)

type resetIntentHandle struct{}

func (*resetIntentHandle) Close()       {}
func (*resetIntentHandle) Clear() error { return nil }

func (a *App) ResetAccount(_, _ string) Result {
	return Result{Code: "ADMIN_AUTH_UNAVAILABLE", Companies: []ipcCompany{}}
}

func (a *App) prepareResetVerification(_ ipcRequest) (*resetIntentHandle, string) {
	return nil, ""
}

func (a *App) clearResetIntent() string {
	return ""
}

func currentUnixUser() (string, error) {
	return "", errors.New("unsupported on windows")
}

func runResetAuthorization(_ context.Context, _, _ string) string {
	return "ADMIN_AUTH_UNAVAILABLE"
}
