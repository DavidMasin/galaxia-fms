package guard

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"slices"
	"strings"
)

type nftables struct{}

// NewFirewall is Linux's own.
func NewFirewall() Firewall { return nftables{} }

const table = "inet galaxia_guard"

func nft(ctx context.Context, script string) (string, error) {
	command := exec.CommandContext(ctx, "nft", "-f", "-")
	if script == "" {
		command = exec.CommandContext(ctx, "nft", "list", "table", "inet", "galaxia_guard")
	}
	command.Stdin = strings.NewReader(script)
	output, err := command.CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("nftables is not installed: sudo apt install nftables")
	}
	if err != nil {
		return "", fmt.Errorf("nft: %s (%w)", strings.TrimSpace(string(output)), err)
	}
	return string(output), nil
}

func mark(policy Policy, own []netip.Prefix) string {
	return "galaxia " + tag(policy, own)
}

func ports(list []int) string {
	return strings.Trim(strings.ReplaceAll(fmt.Sprint(list), " ", ", "), "[]")
}

func rangesText(ranges []Range) string {
	var parts []string
	for _, r := range ranges {
		parts = append(parts, r.String())
	}
	return strings.Join(parts, ", ")
}

// script is the whole table; nft changes it in one step, so there is no moment without it.
func script(policy Policy, own []netip.Prefix) string {
	var text strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&text, format+"\n", args...) }
	line("table %s {}", table)
	line("delete table %s", table)
	blocked := policy.blocked4(own)
	line("table %s {", table)
	line("chain input {")
	line("type filter hook input priority -5; policy accept;")
	line("iif lo accept")
	line("counter comment \"%s\"", mark(policy, own)) // For Check, also when nothing is left to block.
	line("ct state established,related accept")
	line("meta l4proto != { tcp, udp } accept")
	line("tcp dport { %s } accept", ports(openTcp))
	line("udp dport { %s } accept", ports(openUdp))
	// On its own network a computer is known by its adapter as well: another one that takes its address stays out.
	adapters, order := map[netip.Addr][]string{}, []netip.Addr{}
	for _, peer := range policy.Allow {
		address, err := netip.ParseAddr(peer.Ip)
		if err != nil || !address.Is4() || !slices.ContainsFunc(own, func(network netip.Prefix) bool {
			return network.Contains(address)
		}) {
			continue
		}
		if _, there := adapters[address]; !there {
			order = append(order, address)
		}
		adapters[address] = append(adapters[address], peer.Mac)
	}
	for _, address := range order {
		if !slices.Contains(adapters[address], "") {
			line("ip saddr %s ether saddr != { %s } drop", address, strings.Join(slices.Compact(adapters[address]), ", "))
		}
	}
	if len(blocked) > 0 {
		line("ip saddr { %s } drop", rangesText(blocked))
	}
	if six := policy.blockedRanges6(own); len(six) > 0 {
		line("ip6 saddr { %s } drop", rangesText(six))
	}
	line("}")
	line("}")
	return text.String()
}

func (nftables) Apply(ctx context.Context, policy Policy, own []netip.Prefix) error {
	_, err := nft(ctx, script(policy, own))
	return err
}

func (nftables) Check(ctx context.Context, policy Policy, own []netip.Prefix) error {
	output, err := nft(ctx, "")
	if err != nil || !strings.Contains(output, mark(policy, own)) {
		return errMissing
	}
	return nil
}

func (nftables) Clear(ctx context.Context) error {
	_, err := nft(ctx, "table "+table+" {}\ndelete table "+table+"\n")
	return err
}
