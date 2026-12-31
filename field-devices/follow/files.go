// Package follow holds the parts of the follow program that the 3D tracker needs too: the cameras' geometry and video,
// and finding what stands on the floor. What drives the robot is not among them.
package follow

import "embed"

//go:embed view.py robot.py people.py
var Files embed.FS
