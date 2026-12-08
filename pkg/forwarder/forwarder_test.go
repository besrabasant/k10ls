// SPDX-License-Identifier: MIT
// Version: 1.0.0

package forwarder

import (
	"context"
	"testing"
)

// TestRunRejectsInvalidConfig verifies the public blocking API validates before starting workers.
func TestRunRejectsInvalidConfig(t *testing.T) {
	if err := Run(context.Background(), Config{}); err == nil {
		t.Fatal("Run() accepted an empty config")
	}
}

// TestRunRejectsConfigWithoutForwards keeps Run consistent with Start.
func TestRunRejectsConfigWithoutForwards(t *testing.T) {
	if err := Run(context.Background(), Config{Contexts: []Context{{Name: "cluster"}}}); err == nil {
		t.Fatal("Run() accepted a config without forwards")
	}
}
