package fieldctl

import (
	"regexp"
	"strconv"
	"strings"
)

var portNumbers = regexp.MustCompile(`\d+(-\d+)?`)

// firewallRuleHasPorts says whether netsh's description of a rule names every one of the ports, in whatever order
// Windows lists them (it may sort them, or show a range), so that a rule the app made is not taken for a missing one.
func firewallRuleHasPorts(output, ports string) bool {
	numbers := portNumbers.FindAllString(output, -1)
	for _, port := range strings.Split(ports, ",") {
		found := false
		for _, number := range numbers {
			low, high, isRange := strings.Cut(number, "-")
			if !isRange {
				high = low
			}
			if atoiOr(low, -1) <= atoiOr(port, -2) && atoiOr(port, -2) <= atoiOr(high, -1) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func atoiOr(text string, fallback int) int {
	value, err := strconv.Atoi(text)
	if err != nil {
		return fallback
	}
	return value
}
