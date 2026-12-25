package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

type action struct {
	kind   string
	record DNSRecord
}

func reconcile(ctx context.Context, cfg Config, nodes []headscaleNode, current []DNSRecord) ([]action, error) {
	desired, err := desiredRecords(nodes, cfg)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 && !cfg.AllowEmptyNodes {
		return nil, fmt.Errorf("Headscale returned zero nodes; refusing possible mass deletion (set allow_empty_nodes=true to override)")
	}

	existingManaged := make(map[string][]DNSRecord)
	desiredNames := make(map[string]struct{}, len(desired))
	desiredKeys := make([]string, 0, len(desired))
	for key := range desired {
		desiredKeys = append(desiredKeys, key)
		desiredNames[normalizeRecordName(desired[key].Name)] = struct{}{}
	}
	sort.Strings(desiredKeys)
	for _, existing := range current {
		name := normalizeRecordName(existing.Name)
		if _, wanted := desiredNames[name]; wanted && existing.Comment != managedComment {
			return nil, fmt.Errorf("refusing to take over unmanaged Cloudflare record %s %s (id %s)", existing.Type, existing.Name, existing.ID)
		}
		if existing.Comment == managedComment &&
			(existing.Type == "A" || existing.Type == "AAAA") &&
			inManagedSuffix(existing.Name, cfg.DomainSuffix) {
			key := name + "|" + strings.ToUpper(existing.Type)
			existingManaged[key] = append(existingManaged[key], existing)
		}
	}

	var actions []action
	for _, key := range desiredKeys {
		want := desired[key]
		matches := existingManaged[key]
		if len(matches) > 1 {
			return nil, fmt.Errorf("multiple tool-owned Cloudflare records exist for %s %s", want.Type, want.Name)
		}
		if len(matches) == 0 {
			actions = append(actions, action{kind: "create", record: want})
			continue
		}
		have := matches[0]
		want.ID = have.ID
		if have.Content != want.Content || have.Proxied || have.TTL != want.TTL || have.Comment != managedComment {
			actions = append(actions, action{kind: "update", record: want})
		}
	}

	var stale []DNSRecord
	for key, records := range existingManaged {
		if _, wanted := desired[key]; !wanted {
			stale = append(stale, records...)
		}
	}
	sort.Slice(stale, func(i, j int) bool {
		if stale[i].Name == stale[j].Name {
			return stale[i].Type < stale[j].Type
		}
		return stale[i].Name < stale[j].Name
	})
	for _, record := range stale {
		actions = append(actions, action{kind: "delete", record: record})
	}
	return actions, nil
}

func inManagedSuffix(name, suffix string) bool {
	name = normalizeRecordName(name)
	suffix = normalizeRecordName(suffix)
	return name == suffix || strings.HasSuffix(name, "."+suffix)
}

func normalizeRecordName(name string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
}

func runSync(ctx context.Context, cfg Config, apply bool) error {
	nodes, err := readNodes(ctx, cfg)
	if err != nil {
		return err
	}
	client := newCloudflareClient(cfg.APIToken)
	current, err := client.listRecords(ctx, cfg.ZoneID)
	if err != nil {
		return err
	}
	actions, err := reconcile(ctx, cfg, nodes, current)
	if err != nil {
		return err
	}
	if len(actions) == 0 {
		fmt.Println("DNS is already in sync.")
		return nil
	}
	for _, item := range actions {
		fmt.Printf("%s %s %s", item.kind, item.record.Type, item.record.Name)
		if item.kind != "delete" {
			fmt.Printf(" -> %s", item.record.Content)
		}
		fmt.Println()
	}
	if !apply {
		fmt.Println("Dry run only; use --apply to make these changes.")
		return nil
	}
	for _, item := range actions {
		switch item.kind {
		case "create":
			err = client.createRecord(ctx, cfg.ZoneID, item.record)
		case "update":
			err = client.updateRecord(ctx, cfg.ZoneID, item.record)
		case "delete":
			err = client.deleteRecord(ctx, cfg.ZoneID, item.record.ID)
		default:
			err = fmt.Errorf("unknown action %q", item.kind)
		}
		if err != nil {
			return fmt.Errorf("%s %s %s: %w", item.kind, item.record.Type, item.record.Name, err)
		}
	}
	fmt.Printf("Applied %d DNS change(s).\n", len(actions))
	return nil
}
