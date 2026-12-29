package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"net"
	"net/netip"
	"runtime"
)

// TakeRobotAddress gives the adapter one more address, unless another computer answers to it (join.ErrTaken). It is
// done as Galaxia Join does it: in no setting, so that a restart forgets it, and the adapter's others stay as they are.
func (real *RealHardware) TakeRobotAddress(adapter, ip string) error {
	device, prefix, err := robotAddressOn(adapter, ip)
	if err != nil {
		return err
	}
	err = join.NewAddresses().Add(*device, prefix)
	if err != nil && !errors.Is(err, join.ErrTaken) && runtime.GOOS == "windows" && !elevated() {
		return errors.New("Windows wants an administrator for this: start the field app with \"Run as administrator\"")
	}
	return err
}

// DropRobotAddress takes an address off the adapter. One that somebody typed is in Windows' settings too, and would be
// back after a restart.
func (real *RealHardware) DropRobotAddress(ctx context.Context, adapter, ip string) error {
	if runtime.GOOS == "windows" {
		// It fails for an address that is not in the settings, which is most of them.
		_, _ = runQuiet(ctx, "netsh", "interface", "ipv4", "delete", "address", "name="+adapter, "address="+ip,
			"store=persistent")
	}
	device, prefix, err := robotAddressOn(adapter, ip)
	if err != nil {
		return err
	}
	if !real.adapterHas(adapter, ip) {
		return nil
	}
	if err = join.NewAddresses().Remove(*device, prefix); real.adapterHas(adapter, ip) {
		return errors.Join(fmt.Errorf("%s keeps %s", adapter, ip), err)
	}
	return nil
}

// RobotAddressLost says that another computer turned out to have the address too, so that it does not work here.
func (real *RealHardware) RobotAddressLost(adapter, ip string) bool {
	device, prefix, err := robotAddressOn(adapter, ip)
	return err == nil && join.NewAddresses().Lost(*device, prefix)
}

func robotAddressOn(adapter, ip string) (*net.Interface, netip.Prefix, error) {
	device, err := net.InterfaceByName(adapter)
	if err != nil {
		return nil, netip.Prefix{}, fmt.Errorf("no network adapter called %q", adapter)
	}
	address, err := netip.ParseAddr(ip)
	return device, netip.PrefixFrom(address, 24), err
}
