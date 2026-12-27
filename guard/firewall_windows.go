package guard

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"net/netip"
	"os/exec"
	"strings"
	"syscall"
)

type windowsFirewall struct{}

// NewFirewall is Windows' own.
func NewFirewall() Firewall { return windowsFirewall{} }

const (
	policyKey  = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy`
	rulePrefix = "Galaxia guard "
	// Windows takes a list of a thousand, and netsh a command line of 8000 letters; a rule has fewer than both.
	rangesInRule = 100
)

func netsh(ctx context.Context, arguments ...string) error {
	command := exec.CommandContext(ctx, "netsh", append([]string{"advfirewall", "firewall"}, arguments...)...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh: %s (%w)", strings.Join(strings.Fields(string(output)), " "), err)
	}
	return nil
}

// windowsRules are the rules of a policy, name and arguments. In Windows a rule that blocks wins over every rule that
// allows, so it holds whatever the computer's programs opened.
func windowsRules(policy Policy, own []netip.Prefix) map[string][]string {
	rules := map[string][]string{}
	add := func(kind string, ranges []Range) {
		for part := 0; len(ranges) > 0; part++ {
			count := min(len(ranges), rangesInRule)
			var remote []string
			for _, r := range ranges[:count] {
				remote = append(remote, r.String())
			}
			ranges = ranges[count:]
			for protocol, open := range map[string][]int{"TCP": openTcp, "UDP": openUdp} {
				name := fmt.Sprintf("%s%s %s %s %d", rulePrefix, tag(policy, own), kind, protocol, part+1)
				rules[name] = []string{"dir=in", "action=block", "profile=any", "protocol=" + protocol,
					"localport=" + otherPorts(open), "remoteip=" + strings.Join(remote, ",")}
			}
		}
	}
	add("IPv4", policy.blocked4(own))
	add("IPv6", policy.blockedRanges6(own))
	return rules
}

// present are the guard's rules that Windows has, by name, and whether each is on. They are read from the registry,
// because what netsh prints is in the language of Windows.
func present() (map[string]bool, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, policyKey+`\FirewallRules`, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()
	names, err := key.ReadValueNames(0)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, value := range names {
		rule, _, err := key.GetStringValue(value)
		if err != nil {
			continue
		}
		_, name, _ := strings.Cut(rule, "|Name=")
		name, _, _ = strings.Cut(name, "|")
		if strings.HasPrefix(name, rulePrefix) {
			found[name] = strings.Contains(rule, "|Active=TRUE|") && strings.Contains(rule, "|Action=Block|") &&
				strings.Contains(rule, "|Dir=In|")
		}
	}
	return found, nil
}

func (windowsFirewall) Apply(ctx context.Context, policy Policy, own []netip.Prefix) error {
	found, err := present()
	if err != nil {
		return err
	}
	// The new rules come before the old ones go, so that there is no moment without any.
	rules := windowsRules(policy, own)
	for name, arguments := range rules {
		if works, there := found[name]; works {
			continue
		} else if there {
			if err := netsh(ctx, "delete", "rule", "name="+name); err != nil {
				return err
			}
		}
		if err := netsh(ctx, append([]string{"add", "rule", "name=" + name}, arguments...)...); err != nil {
			return err
		}
	}
	return remove(ctx, found, rules)
}

func remove(ctx context.Context, found map[string]bool, keep map[string][]string) error {
	var problems []error
	for name := range found {
		if _, wanted := keep[name]; !wanted {
			problems = append(problems, netsh(ctx, "delete", "rule", "name="+name))
		}
	}
	return errors.Join(problems...)
}

func (windowsFirewall) Check(ctx context.Context, policy Policy, own []netip.Prefix) error {
	found, err := present()
	if err != nil {
		return err
	}
	for name := range windowsRules(policy, own) {
		if !found[name] {
			return errMissing
		}
	}
	// Rules do nothing while the firewall is off, for the kind of network Windows takes the field's for.
	for _, profile := range []string{"DomainProfile", "StandardProfile", "PublicProfile"} {
		for _, path := range []string{policyKey + `\` + profile, `SOFTWARE\Policies\Microsoft\WindowsFirewall\` + profile} {
			key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			value, _, err := key.GetIntegerValue("EnableFirewall")
			key.Close()
			if err == nil && value == 0 {
				return ErrOff
			}
		}
	}
	return nil
}

func (windowsFirewall) Clear(ctx context.Context) error {
	found, err := present()
	if err != nil {
		return err
	}
	return remove(ctx, found, nil)
}
