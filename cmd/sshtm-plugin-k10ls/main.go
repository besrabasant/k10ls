// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Command sshtm-plugin-k10ls serves Kubernetes forwarding hooks to sshtm.
package main

import (
	"log"

	"github.com/besrabasant/ssh-tunnel-manager/pkg/pluginapi"
)

func main() {
	implementation, err := New(pluginapi.ConfigDir())
	if err != nil {
		log.Fatal(err)
	}
	pluginapi.Serve(implementation)
}
