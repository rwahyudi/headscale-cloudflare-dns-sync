package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const managedComment = "managed-by=headscale-cloudflare-dns-sync"

var validDNSLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

type Config struct {
	ZoneID           string   `json:"zone_id"`
	ZoneName         string   `json:"zone_name"`
	DomainSuffix     string   `json:"domain_suffix"`
	APIToken         string   `json:"api_token"`
	HeadscaleCommand string   `json:"headscale_command"`
	HeadscaleArgs    []string `json:"headscale_args"`
	IncludeIPv6      bool     `json:"include_ipv6"`
	AllowEmptyNodes  bool     `json:"allow_empty_nodes"`
}

func defaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".config", "headscale-cloudflare-dns-sync", "config.json"), nil
}

func loadConfig(path string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %q: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return cfg, fmt.Errorf("stat config %q: %w", path, err)
	}
	if info.Mode().Perm()&0077 != 0 {
		return cfg, fmt.Errorf("config %q permissions are %04o; restrict it to owner-only access with chmod 600", path, info.Mode().Perm())
	}
	if err := cfg.validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if strings.TrimSpace(c.ZoneID) == "" || strings.Contains(c.ZoneID, "replace-with") {
		return errors.New("set zone_id to the Cloudflare zone ID")
	}
	if strings.TrimSpace(c.APIToken) == "" {
		return errors.New("set api_token in the private config file")
	}
	if strings.TrimSpace(c.HeadscaleCommand) == "" {
		return errors.New("headscale_command must not be empty")
	}
	if len(c.HeadscaleArgs) == 0 {
		return errors.New("headscale_args must not be empty")
	}
	zone := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(c.ZoneName)), ".")
	suffix := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(c.DomainSuffix)), ".")
	if !validDNSName(zone) {
		return errors.New("zone_name must be a DNS zone, such as labnetwork.com")
	}
	if !validDNSName(suffix) {
		return errors.New("domain_suffix must be a DNS name, such as mesh.labnetwork.com")
	}
	if suffix != zone && !strings.HasSuffix(suffix, "."+zone) {
		return fmt.Errorf("domain_suffix %q must be the zone name %q or a subdomain of it", suffix, zone)
	}
	if strings.Contains(suffix, "rwahyudi.com") {
		return errors.New("public example settings must not contain rwahyudi.com")
	}
	return nil
}

func validDNSName(name string) bool {
	if name == "" || len(name) > 253 {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if !validDNSLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func writeDefaultConfig(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("config already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check config path: %w", err)
	}

	const starter = `{
  "zone_id": "replace-with-cloudflare-zone-id",
  "zone_name": "labnetwork.com",
  "domain_suffix": "mesh.labnetwork.com",
  "api_token": "",
  "headscale_command": "podman",
  "headscale_args": ["exec", "headscale", "headscale", "nodes", "list", "--output", "json"],
  "include_ipv6": true,
  "allow_empty_nodes": false
}
`
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(starter), 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}
