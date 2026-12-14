package ipc

import (
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func validErrorDetailForOperation(op string, r Response) bool {
	if (op == "access.change-password" || op == "access.renew-recovery") &&
		r.Code == foundation.Unauthenticated && r.ErrorDetail != nil &&
		r.ErrorDetail.Reason == access.WrongPasswordReason && r.ErrorDetail.Entity == "" {
		return true
	}
	if op == equipment.SetPulsePolicyOp && r.Code == foundation.Invalid && r.ErrorDetail != nil && r.ErrorDetail.Entity == "" {
		return equipment.IsPulsePolicyRangeError(r.ErrorDetail.Reason)
	}
	return validErrorDetail(r)
}
