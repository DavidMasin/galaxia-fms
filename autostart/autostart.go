// Package autostart lets a program start when the user of a Windows computer signs in. That is the way that needs no
// administrator, and a program that runs before anyone signs in could not open the cameras on every computer. On other
// systems it answers errors.ErrUnsupported: there the service manager starts programs.
//
// A program that should also come back when it fails is run by a keeper: see camera.KeepRunning, and "keep" in
// cmd/galaxia-camera for how the two fit together.
package autostart
