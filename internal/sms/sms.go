package sms

import "context"

// Client defines the interface abstraction for messaging systems.
// Any new SMS provider you add just needs to implement this method.
type Client interface {
	Send(ctx context.Context, toPhoneNumber, message string) error
}
