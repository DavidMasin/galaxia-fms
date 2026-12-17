//go:build !windows

package fieldctl

import (
	"context"
	"errors"
)

// Away from Windows there is no shared folder: the field PC is a Windows computer.
func (real *RealHardware) SetupShare(ctx context.Context, setup ShareSetup) error {
	return errors.New("the shared folder is made on Windows only")
}

func (real *RealHardware) RemoveShare(ctx context.Context, setup ShareSetup) error {
	return nil
}

func (real *RealHardware) SetShareFirewall(ctx context.Context, addresses []string) error {
	return nil
}
