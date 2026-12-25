package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strings"
)

type headscaleNode struct {
	Name      string   `json:"name"`
	GivenName string   `json:"given_name"`
	Addresses []string `json:"ip_addresses"`
}

var invalidLabelChar = regexp.MustCompile(`[^a-z0-9-]+`)

func readNodes(ctx context.Context, cfg Config) ([]headscaleNode, error) {
	cmd := exec.CommandContext(ctx, cfg.HeadscaleCommand, cfg.HeadscaleArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("run Headscale CLI: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var nodes []headscaleNode
	if err := json.Unmarshal(out, &nodes); err != nil {
		return nil, fmt.Errorf("decode Headscale node JSON: %w", err)
	}
	if nodes == nil {
		nodes = []headscaleNode{}
	}
	return nodes, nil
}

func nodeLabel(node headscaleNode) (string, error) {
	label := strings.ToLower(strings.TrimSpace(node.GivenName))
	if label == "" {
		label = strings.ToLower(strings.TrimSpace(node.Name))
	}
	label = strings.Trim(label, ".")
	label = invalidLabelChar.ReplaceAllString(label, "-")
	label = strings.Trim(label, "-")
	if label == "" || len(label) > 63 {
		return "", fmt.Errorf("node %q has an invalid DNS label after normalization", node.Name)
	}
	return label, nil
}

func desiredRecords(nodes []headscaleNode, cfg Config) (map[string]DNSRecord, error) {
	suffix := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cfg.DomainSuffix)), ".")
	desired := make(map[string]DNSRecord)
	names := make(map[string]string)
	for _, node := range nodes {
		label, err := nodeLabel(node)
		if err != nil {
			return nil, err
		}
		hostname := label + "." + suffix
		if len(hostname) > 253 {
			return nil, fmt.Errorf("node %q produces a hostname longer than 253 characters", node.Name)
		}
		if prior, exists := names[hostname]; exists {
			return nil, fmt.Errorf("node names %q and %q both normalize to %s", prior, node.Name, hostname)
		}
		names[hostname] = node.Name

		for _, address := range node.Addresses {
			ip := net.ParseIP(strings.TrimSpace(address))
			if ip == nil {
				return nil, fmt.Errorf("node %q has invalid IP address %q", node.Name, address)
			}
			typeName := "A"
			content := ip.String()
			if ip.To4() == nil {
				if !cfg.IncludeIPv6 {
					continue
				}
				typeName = "AAAA"
			}
			key := strings.ToLower(hostname) + "|" + typeName
			if prior, exists := desired[key]; exists && prior.Content != content {
				return nil, fmt.Errorf("node %q has multiple different %s addresses for %s", node.Name, typeName, hostname)
			}
			desired[key] = DNSRecord{
				Type:    typeName,
				Name:    hostname,
				Content: content,
				Comment: managedComment,
				Proxied: false,
				TTL:     1,
			}
		}
	}
	return desired, nil
}
