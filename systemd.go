package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func installSystemd(configPath string) error {
	if _, err := loadConfig(configPath); err != nil {
		return fmt.Errorf("configure a valid private config before installing the timer: %w", err)
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable path: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find home directory: %w", err)
	}
	configPath, err = filepath.Abs(configPath)
	if err != nil {
		return fmt.Errorf("make config path absolute: %w", err)
	}
	unitDir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(unitDir, 0755); err != nil {
		return fmt.Errorf("create systemd user unit directory: %w", err)
	}
	service := fmt.Sprintf(`[Unit]
Description=Synchronize Headscale nodes to Cloudflare DNS

[Service]
Type=oneshot
ExecStart=%s sync --config %s --apply
`, systemdEscape(executable), systemdEscape(configPath))
	timer := `[Unit]
Description=Sync Headscale DNS records every five minutes

[Timer]
OnBootSec=2m
OnUnitActiveSec=5m
AccuracySec=30s
Unit=headscale-cloudflare-dns-sync.service

[Install]
WantedBy=timers.target
`
	if err := os.WriteFile(filepath.Join(unitDir, "headscale-cloudflare-dns-sync.service"), []byte(service), 0644); err != nil {
		return fmt.Errorf("write service unit: %w", err)
	}
	if err := os.WriteFile(filepath.Join(unitDir, "headscale-cloudflare-dns-sync.timer"), []byte(timer), 0644); err != nil {
		return fmt.Errorf("write timer unit: %w", err)
	}
	for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", "enable", "--now", "headscale-cloudflare-dns-sync.timer"}} {
		cmd := exec.Command("systemctl", args...)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
		}
	}
	fmt.Println("Enabled systemd user timer: runs two minutes after boot, then every five minutes.")
	fmt.Println("Check with: systemctl --user status headscale-cloudflare-dns-sync.timer")
	return nil
}

func systemdEscape(value string) string {
	value = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(value)
	return `"` + value + `"`
}
