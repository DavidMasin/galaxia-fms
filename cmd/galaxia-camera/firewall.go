package main

import (
	"github.com/DavidMasin/galaxia-fms/camera"
	"slices"
	"strconv"
	"strings"
)

// firewallNeeds are the ports that others reach: the cameras, the question who receives, and phones.
var firewallNeeds = []struct {
	protocol string
	number   string // The protocol's, as Windows keeps it.
	ports    []string
}{
	{"TCP", "6", []string{strconv.Itoa(camera.DefaultPort), strconv.Itoa(camera.PhonePort)}},
	{"UDP", "17", []string{strconv.Itoa(camera.DefaultPort)}},
}

// lets says whether Windows' firewall lets others reach a program, from its rules as the registry has them, such as
// v2.32|Action=Block|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=C:\a.exe|Name=a|. What netsh prints is in the
// language of Windows. A block is stronger than a permission, and Windows makes one when its question is not answered.
//
// A person who answers it allows one kind of network, public or private. That does until Windows takes the network for
// the other kind, so everywhere asks for more.
func lets(rules []string, program string, everywhere bool) bool {
	open := make([]bool, len(firewallNeeds))
	for _, rule := range rules {
		fields := map[string][]string{}
		for _, field := range strings.Split(rule, "|") {
			if name, value, found := strings.Cut(field, "="); found {
				fields[name] = append(fields[name], value)
			}
		}
		is := func(name, value string) bool {
			return len(fields[name]) == 1 && strings.EqualFold(fields[name][0], value)
		}
		if !is("Active", "TRUE") || !is("Dir", "In") || !is("App", program) {
			continue
		}
		if is("Action", "Block") {
			return false
		}
		for i, need := range firewallNeeds {
			// Without ports it is for all of them, and without a profile for every kind of network.
			ports := fields["LPort"]
			hasPorts := len(ports)+len(fields["LPort2_10"]) == 0 ||
				!slices.ContainsFunc(need.ports, func(port string) bool { return !slices.Contains(ports, port) })
			if is("Action", "Allow") && is("Protocol", need.number) && hasPorts &&
				(!everywhere || len(fields["Profile"]) == 0) {
				open[i] = true
			}
		}
	}
	return !slices.Contains(open, false)
}
