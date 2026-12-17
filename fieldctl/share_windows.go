package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func (real *RealHardware) SetupShare(ctx context.Context, setup ShareSetup) error {
	return runShareScript(ctx, shareSetupScript, "GALAXIA_SHARE_FOLDER="+setup.Folder,
		"GALAXIA_SHARE_NAME="+setup.Name, "GALAXIA_SHARE_READ="+setup.ReadPassword,
		"GALAXIA_SHARE_WRITE="+setup.WritePassword)
}

func (real *RealHardware) RemoveShare(ctx context.Context, setup ShareSetup) error {
	return runShareScript(ctx, shareRemoveScript)
}

// SetShareFirewall lets only these addresses reach the file-sharing port; none takes the rule away.
func (real *RealHardware) SetShareFirewall(ctx context.Context, addresses []string) error {
	_, _ = runQuiet(ctx, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+shareFirewallRule)
	if len(addresses) == 0 {
		return nil
	}
	output, err := runQuiet(ctx, "netsh", "advfirewall", "firewall", "add", "rule", "name="+shareFirewallRule,
		"dir=in", "action=allow", "protocol=TCP", "localport=445", "remoteip="+strings.Join(addresses, ","),
		"profile=any")
	if err != nil {
		return fmt.Errorf("netsh: %s (%v)", output, err)
	}
	return nil
}

func runShareScript(ctx context.Context, script string, env ...string) error {
	command := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", script)
	command.Env = append(os.Environ(), env...)
	hideWindow(command)
	output, err := command.CombinedOutput()
	if err == nil {
		return nil
	}
	text := strings.TrimSpace(string(output))
	if strings.Contains(text, "Access is denied") || strings.Contains(text, "elevation") {
		return errors.New("Windows wants an administrator for this: start the field app with \"Run as administrator\"")
	}
	return fmt.Errorf("%s", firstErrorLine(text, err))
}

// firstErrorLine is the part of PowerShell's error worth showing: the message, without the script position after it.
func firstErrorLine(output string, err error) string {
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "At line:") {
			return line
		}
	}
	return err.Error()
}
