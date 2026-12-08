// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package forwarder exposes k10ls forwarding as a cancellable library API.
package forwarder

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/besrabasant/k10ls/internal"
)

// Config describes the Kubernetes contexts and resources to forward.
type Config = internal.Config

// Context configures forwards for one kubeconfig context.
type Context = internal.Context

// Service describes a Service whose ready backing Pods should be forwarded.
type Service = internal.Service

// Pod describes a Pod to forward directly.
type Pod = internal.Pod

// Selector describes a label query whose first ready Pod should be forwarded.
type Selector = internal.Selector

// PortMap maps a Pod port to a local port.
type PortMap = internal.PortMap

// TargetKind identifies a Kubernetes resource used to select a Pod.
type TargetKind = internal.TargetKind

// Target describes the configured resource used to find a forwarding Pod.
type Target = internal.Target

// ValidateConfig rejects invalid forwarding configuration before startup.
func ValidateConfig(config Config) error { return internal.ValidateConfig(config) }

// Run validates the config, starts configured forwards, and waits for cancellation.
func Run(ctx context.Context, config Config) error {
	if err := ValidateConfig(config); err != nil {
		return err
	}
	if configuredForwardCount(config) == 0 {
		return errors.New("at least one forward is required")
	}
	return internal.Run(ctx, &config)
}

// Handle controls a set of forwards started through Start.
type Handle struct {
	cancel   context.CancelFunc
	done     chan struct{}
	ready    chan struct{}
	expected int
	mu       sync.RWMutex
	err      error
}

// Start validates and starts configured forwards under a managed context.
func Start(ctx context.Context, config Config) (*Handle, error) {
	if err := ValidateConfig(config); err != nil {
		return nil, err
	}
	expected := configuredForwardCount(config)
	if expected == 0 {
		return nil, errors.New("at least one forward is required")
	}
	runCtx, cancel := context.WithCancel(ctx)
	handle := &Handle{cancel: cancel, done: make(chan struct{}), ready: make(chan struct{}, expected), expected: expected}
	go handle.run(runCtx, config)
	return handle, nil
}

// run serves the forwarding workers and records their final error.
func (handle *Handle) run(ctx context.Context, config Config) {
	err := internal.RunWithReady(ctx, &config, func() { handle.ready <- struct{}{} })
	handle.mu.Lock()
	handle.err = err
	handle.mu.Unlock()
	close(handle.done)
}

// WaitReady blocks until every configured forward has bound its local listener.
func (handle *Handle) WaitReady(ctx context.Context) error {
	for ready := 0; ready < handle.expected; ready++ {
		if err := handle.waitOneReady(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (handle *Handle) waitOneReady(ctx context.Context) error {
	select {
	case <-handle.ready:
		return nil
	case <-handle.done:
		return fmt.Errorf("forwarder stopped before all listeners were ready: %w", handle.runError())
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (handle *Handle) runError() error {
	handle.mu.RLock()
	defer handle.mu.RUnlock()
	return handle.err
}

func configuredForwardCount(config Config) int {
	count := 0
	for _, item := range config.Contexts {
		count += len(item.Svc) + len(item.Pods) + len(item.LabelSelectors)
	}
	return count
}

// Wait blocks until all forwards stop or the waiting context is cancelled.
func (handle *Handle) Wait(ctx context.Context) error {
	select {
	case <-handle.done:
		handle.mu.RLock()
		defer handle.mu.RUnlock()
		return handle.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close cancels all forwards and waits for their workers to exit.
func (handle *Handle) Close(ctx context.Context) error {
	handle.cancel()
	return handle.Wait(ctx)
}
