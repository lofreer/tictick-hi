// Authenticator enrollment is separate from activation and login.
package data

import "errors"

var (
	ErrMFARequired = errors.New("second factor required")
	ErrMFAInvalid  = errors.New("verification failed")
	ErrMFAState    = errors.New("authenticator state changed or setup expired")
)

type MFAStatus struct {
	Enabled           bool `json:"enabled"`
	RecoveryRemaining int  `json:"recoveryRemaining"`
	RecentRecovery    bool `json:"recentRecovery"`
}

type MFARequest struct {
	CurrentPassword string `json:"currentPassword,omitempty"`
	Code            string `json:"code,omitempty"`
}

type MFASetup struct {
	QRCode        string   `json:"qrCode"`
	Secret        string   `json:"secret"`
	RecoveryCodes []string `json:"recoveryCodes"`
}
