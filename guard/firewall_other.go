//go:build !windows && !linux

package guard

import (
	"context"
	"errors"
	"net/netip"
)

type noFirewall struct{}

// NewFirewall is one that does nothing: only Windows and Linux are done.
func NewFirewall() Firewall { return noFirewall{} }

var errSystem = errors.New("this works on Windows and Linux only")

func (noFirewall) Apply(context.Context, Policy, []netip.Prefix) error { return errSystem }
func (noFirewall) Check(context.Context, Policy, []netip.Prefix) error { return errSystem }
func (noFirewall) Clear(context.Context) error                         { return nil }
