package users

import "errors"

// ErrIntegrationDisabled makes it explicit that metadata management is not
// the same as provisioning a working tunnel account.
var ErrIntegrationDisabled = errors.New("service integration is not enabled")

type AccessService interface {
	Provision(username string) error
	Revoke(username string) error
}

type DisabledAdapter struct{}

func (DisabledAdapter) Provision(string) error { return ErrIntegrationDisabled }
func (DisabledAdapter) Revoke(string) error    { return ErrIntegrationDisabled }
