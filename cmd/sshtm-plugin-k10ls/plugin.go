// SPDX-License-Identifier: MIT
// Version: 1.0.0

package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/besrabasant/k10ls/pkg/forwarder"
	"github.com/besrabasant/ssh-tunnel-manager/pkg/pluginapi"
)

const listenerReadyTimeout = 30 * time.Second

// activeForward holds a reservation while Kubernetes forwarding starts and its ready handle.
type activeForward struct {
	handle *forwarder.Handle
	cancel context.CancelFunc
}

// Plugin owns Kubernetes forwarding processes for active matching SSH profiles.
type Plugin struct {
	profiles map[string]forwarder.Config
	mu       sync.Mutex
	active   map[string]*activeForward
}

// New loads profile-scoped Kubernetes forwarding settings.
func New(configDir string) (*Plugin, error) {
	value, err := loadSettings(configDir)
	if err != nil {
		return nil, err
	}
	return &Plugin{profiles: value.Profiles, active: make(map[string]*activeForward)}, nil
}

// HandleHook applies one sshtm tunnel lifecycle event.
func (plugin *Plugin) HandleHook(ctx context.Context, request pluginapi.HookRequest) error {
	switch request.Hook {
	case pluginapi.HookAfterStart:
		return plugin.startProfile(ctx, request.Session.ProfileName)
	case pluginapi.HookAfterStop:
		return plugin.stopProfile(ctx, request.Session.ProfileName)
	default:
		return nil
	}
}

// startProfile starts one configured Kubernetes forward set for an SSH profile.
func (plugin *Plugin) startProfile(ctx context.Context, name string) error {
	config, configured := plugin.profiles[name]
	if !configured {
		return nil
	}
	return plugin.startForward(ctx, name, config)
}

// startForward reserves the profile before starting work so stop hooks can cancel startup.
func (plugin *Plugin) startForward(ctx context.Context, name string, config forwarder.Config) error {
	runCtx, cancel := context.WithCancel(context.Background())
	active := &activeForward{cancel: cancel}
	if !plugin.reserveProfile(name, active) {
		cancel()
		return nil
	}
	handle, err := forwarder.Start(runCtx, config)
	if err != nil {
		cancel()
		plugin.removeProfile(name, active)
		return fmt.Errorf("start Kubernetes forwards: %w", err)
	}
	if !plugin.attachHandle(name, active, handle) {
		cancel()
		_ = handle.Close(context.Background())
		return nil
	}
	return plugin.waitAndStore(ctx, name, active)
}

// waitAndStore waits for all configured listeners and clears failed startup state.
func (plugin *Plugin) waitAndStore(ctx context.Context, name string, active *activeForward) error {
	readyCtx, stopWaiting := context.WithTimeout(ctx, listenerReadyTimeout)
	defer stopWaiting()
	if err := active.handle.WaitReady(readyCtx); err != nil {
		plugin.removeProfile(name, active)
		active.cancel()
		_ = active.handle.Close(context.Background())
		return fmt.Errorf("wait for Kubernetes listeners: %w", err)
	}
	return nil
}

// stopProfile cancels both starting and ready forwards for one SSH profile.
func (plugin *Plugin) stopProfile(ctx context.Context, name string) error {
	active, exists := plugin.takeActive(name)
	if !exists {
		return nil
	}
	active.cancel()
	if active.handle == nil {
		return nil
	}
	return active.handle.Close(ctx)
}

// reserveProfile records startup before contacting Kubernetes, so a stop hook can cancel it.
func (plugin *Plugin) reserveProfile(name string, active *activeForward) bool {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	if _, exists := plugin.active[name]; exists {
		return false
	}
	plugin.active[name] = active
	return true
}

// attachHandle connects a started forward only while its profile reservation remains active.
func (plugin *Plugin) attachHandle(name string, active *activeForward, handle *forwarder.Handle) bool {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	if plugin.active[name] != active {
		return false
	}
	active.handle = handle
	return true
}

// removeProfile clears only the reservation owned by the caller.
func (plugin *Plugin) removeProfile(name string, active *activeForward) {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	if plugin.active[name] == active {
		delete(plugin.active, name)
	}
}

func (plugin *Plugin) takeActive(name string) (*activeForward, bool) {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	active, exists := plugin.active[name]
	delete(plugin.active, name)
	return active, exists
}
