//go:build !windows && !linux && !darwin

package join

import (
	"errors"
	"net"
	"net/netip"
)

type noAddresses struct{}

// NewAddresses is this system's.
func NewAddresses() Addresses { return noAddresses{} }

func (noAddresses) Add(net.Interface, netip.Prefix) error    { return errors.ErrUnsupported }
func (noAddresses) Lost(net.Interface, netip.Prefix) bool    { return false }
func (noAddresses) Remove(net.Interface, netip.Prefix) error { return nil }
