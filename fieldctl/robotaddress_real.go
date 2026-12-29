package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"net"
	"net/netip"
	"runtime"
	"time"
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

// RobotAnswers says whether the robot answers at address, for a program that chooses no address of its own, as Galaxia.
// As long as nobody is at the robot's address, Windows sends what is for it to another adapter's gateway. So this asks
// from the computer's own address there first, which can only go out of the right adapter: that finds a robot that was
// switched on later.
func (real *RealHardware) RobotAnswers(ctx context.Context, own, address string) bool {
	dialer := net.Dialer{Timeout: time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(own)}}
	connection, err := dialer.DialContext(ctx, "tcp4", address)
	if err != nil {
		return false
	}
	connection.Close()
	return real.Answers(ctx, address)
}

// DropRobotAddress takes an address off the adapter. One that somebody typed is in Windows' settings too, and would be
// back after a restart; forGood takes it out of those as well.
func (real *RealHardware) DropRobotAddress(ctx context.Context, adapter, ip string, forGood bool) error {
	if forGood && runtime.GOOS == "windows" {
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
