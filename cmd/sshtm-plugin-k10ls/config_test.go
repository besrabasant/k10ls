// SPDX-License-Identifier: MIT
// Version: 1.0.0

package main

import (
	"testing"
)

// TestDecodeSettingsReadsTOML checks the plugin profile and nested Kubernetes mapping.
func TestDecodeSettingsReadsTOML(t *testing.T) {
	data := []byte(`[profiles.nesecure-dev-ctrl]
[[profiles.nesecure-dev-ctrl.context]]
name = "nesecure-dev-ctrl"
namespace = "nesecure-dev"
kubeconfig = "/tmp/dev.kubeconfig"
[[profiles.nesecure-dev-ctrl.context.svc]]
name = "nesecure-controller-front"
ports = [{ source = "80", target = "8080" }]
`)
	settings, err := decodeSettings(data)
	if err != nil {
		t.Fatalf("decodeSettings() error = %v", err)
	}
	config := settings.Profiles["nesecure-dev-ctrl"]
	if len(config.Contexts) != 1 || config.Contexts[0].Svc[0].Ports[0].Target != "8080" {
		t.Fatalf("decoded config = %#v, want front service on local port 8080", config)
	}
}

// TestDecodeSettingsRejectsJSON keeps the plugin's settings format unambiguous.
func TestDecodeSettingsRejectsJSON(t *testing.T) {
	if _, err := decodeSettings([]byte(`{"profiles":{}}`)); err == nil {
		t.Fatal("decodeSettings() accepted JSON")
	}
}
