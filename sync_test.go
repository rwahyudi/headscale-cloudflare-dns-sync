package main

import (
	"context"
	"testing"
)

func testConfig() Config {
	return Config{
		ZoneID:           "zone-id",
		ZoneName:         "labnetwork.com",
		DomainSuffix:     "mesh.labnetwork.com",
		APIToken:         "test-token",
		HeadscaleCommand: "podman",
		HeadscaleArgs:    []string{"exec", "headscale", "headscale", "nodes", "list", "--output", "json"},
		IncludeIPv6:      true,
	}
}

func TestDesiredRecordsUsesGivenNameAndBothAddressFamilies(t *testing.T) {
	nodes := []headscaleNode{{
		Name:      "UPPER-name",
		GivenName: "lower-name",
		Addresses: []string{"100.64.0.3", "fd7a:115c:a1e0::3"},
	}}
	got, err := desiredRecords(nodes, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("wanted two records, got %d", len(got))
	}
	if got["lower-name.mesh.labnetwork.com|A"].Content != "100.64.0.3" {
		t.Fatalf("unexpected A record: %#v", got)
	}
	if got["lower-name.mesh.labnetwork.com|AAAA"].Content != "fd7a:115c:a1e0::3" {
		t.Fatalf("unexpected AAAA record: %#v", got)
	}
}

func TestReconcileRefusesUnmanagedCollision(t *testing.T) {
	nodes := []headscaleNode{{Name: "node1", Addresses: []string{"100.64.0.1"}}}
	current := []DNSRecord{{ID: "manual-id", Type: "A", Name: "node1.mesh.labnetwork.com", Content: "192.0.2.1"}}
	_, err := reconcile(context.Background(), testConfig(), nodes, current)
	if err == nil {
		t.Fatal("expected unmanaged record collision to be refused")
	}
}

func TestReconcileRefusesUnmanagedRecordOfDifferentTypeAtDesiredName(t *testing.T) {
	nodes := []headscaleNode{{Name: "node1", Addresses: []string{"100.64.0.1"}}}
	current := []DNSRecord{{
		ID: "manual-cname", Type: "CNAME", Name: "node1.mesh.labnetwork.com.",
		Content: "operator.example.net",
	}}
	_, err := reconcile(context.Background(), testConfig(), nodes, current)
	if err == nil {
		t.Fatal("expected same-name unmanaged record collision to be refused")
	}
}

func TestReconcileCreatesThenDeletesOnlyManaged(t *testing.T) {
	nodes := []headscaleNode{{Name: "node1", Addresses: []string{"100.64.0.1"}}}
	current := []DNSRecord{{
		ID: "old-id", Type: "A", Name: "old.mesh.labnetwork.com", Content: "100.64.0.2", Comment: managedComment,
	}}
	actions, err := reconcile(context.Background(), testConfig(), nodes, current)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0].kind != "create" || actions[1].kind != "delete" {
		t.Fatalf("unexpected actions: %#v", actions)
	}
}

func TestReconcileRefusesEmptyInventoryByDefault(t *testing.T) {
	_, err := reconcile(context.Background(), testConfig(), nil, []DNSRecord{{
		ID: "owned-id", Type: "A", Name: "node1.mesh.labnetwork.com", Content: "100.64.0.1", Comment: managedComment,
	}})
	if err == nil {
		t.Fatal("expected empty inventory safeguard")
	}
}

func TestReconcileIgnoresOwnedRecordsOutsideConfiguredSuffix(t *testing.T) {
	nodes := []headscaleNode{{Name: "node1", Addresses: []string{"100.64.0.1"}}}
	current := []DNSRecord{{
		ID: "other-owned-id", Type: "A", Name: "outside.otherdomain.net", Content: "100.64.0.2", Comment: managedComment,
	}}
	actions, err := reconcile(context.Background(), testConfig(), nodes, current)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].kind != "create" {
		t.Fatalf("unexpected actions: %#v", actions)
	}
}

func TestReconcileDoesNotDeleteOtherOwnedRecordTypes(t *testing.T) {
	nodes := []headscaleNode{{Name: "node1", Addresses: []string{"100.64.0.1"}}}
	current := []DNSRecord{{
		ID: "owned-txt-id", Type: "TXT", Name: "old.mesh.labnetwork.com",
		Content: "operator-managed", Comment: managedComment,
	}}
	actions, err := reconcile(context.Background(), testConfig(), nodes, current)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].kind != "create" {
		t.Fatalf("unexpected actions: %#v", actions)
	}
}

func TestConfigRejectsInvalidDNSNames(t *testing.T) {
	cfg := testConfig()
	cfg.ZoneName = "bad..labnetwork.com"
	if err := cfg.validate(); err == nil {
		t.Fatal("expected invalid zone name to be rejected")
	}
	cfg = testConfig()
	cfg.DomainSuffix = "-bad.labnetwork.com"
	if err := cfg.validate(); err == nil {
		t.Fatal("expected invalid suffix to be rejected")
	}
}

func TestConfigAcceptsCustomZoneAndSuffix(t *testing.T) {
	cfg := testConfig()
	cfg.ZoneName = "custom.example"
	cfg.DomainSuffix = "mesh.custom.example"
	if err := cfg.validate(); err != nil {
		t.Fatalf("expected custom zone config to be accepted, got %v", err)
	}
}
