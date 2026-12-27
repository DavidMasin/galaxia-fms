//go:build !linux && !windows

package camera

func openCameraControls(string) (cameraControls, error) { return nil, errNoControls }
