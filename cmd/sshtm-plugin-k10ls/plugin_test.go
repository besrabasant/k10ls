// SPDX-License-Identifier: MIT
// Version: 1.0.0

package main

import (
	"testing"
)

// TestProfileReservationAllowsOnlyOneStart prevents duplicate forwards for one SSH profile.
func TestProfileReservationAllowsOnlyOneStart(t *testing.T) {
	plugin := Plugin{active: make(map[string]*activeForward)}
	if !plugin.reserveProfile("profile", &activeForward{}) {
		t.Fatal("first reservation failed")
	}
	if plugin.reserveProfile("profile", &activeForward{}) {
		t.Fatal("second reservation succeeded")
	}
}

// TestStoppedReservationCannotAttachHandle prevents startup from surviving an earlier stop.
func TestStoppedReservationCannotAttachHandle(t *testing.T) {
	plugin := Plugin{active: make(map[string]*activeForward)}
	active := &activeForward{}
	plugin.reserveProfile("profile", active)
	plugin.takeActive("profile")
	if plugin.attachHandle("profile", active, nil) {
		t.Fatal("stopped startup reservation accepted a handle")
	}
}
