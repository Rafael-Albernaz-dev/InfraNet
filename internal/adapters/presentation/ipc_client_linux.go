//go:build !windows

package presentation

import (
	"context"
	"infradesktop/internal/adapters/ipc"
)

type (
	ipcRequest        = ipc.Request
	ipcResponse       = ipc.Response
	ipcCompany        = ipc.Company
	ipcBranding       = ipc.Branding
	ipcEquipmentInput = ipc.EquipmentInput
	ipcErrorDetail    = ipc.ErrorDetail
)

type ipcClient interface {
	Call(ctx context.Context, q ipcRequest) ipcResponse
	ResetIntentPending() (bool, error)
	BeginResetIntent() (*ipc.ResetIntent, error)
	LockResetIntent() (*ipc.ResetIntent, error)
}

func New(c *ipc.AccountClient) *App {
	return newApp(c)
}
