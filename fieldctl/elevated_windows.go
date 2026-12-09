package fieldctl

import "golang.org/x/sys/windows"

// elevated says whether this app runs as administrator, which changing the adapter's address needs.
func elevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
