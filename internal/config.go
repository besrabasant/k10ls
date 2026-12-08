// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package internal implements validated Kubernetes tunnel configuration and forwarding.
package internal

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/labels"
)

const (
	// defaultNamespace is used when a context or resource omits its namespace.
	defaultNamespace = "default"
	// defaultAddress listens on all interfaces unless configured otherwise.
	defaultAddress = "0.0.0.0"
	// retryStart is the delay before the first reconnect attempt.
	retryStart = 2 * time.Second
	// retryMaximum bounds the delay between reconnect attempts.
	retryMaximum = 30 * time.Second
)

// Config contains global settings and Kubernetes contexts to forward.
type Config struct {
	GlobalKubeConfig string    `toml:"global_kubeconfig,omitempty" json:"global_kubeconfig,omitempty"`
	DefaultAddress   string    `toml:"default_address,omitempty" json:"default_address,omitempty"`
	Contexts         []Context `toml:"context" json:"contexts"`
}

// Context configures forwards for one kubeconfig context.
type Context struct {
	Name           string     `toml:"name" json:"name"`
	Address        string     `toml:"address" json:"address,omitempty"`
	Namespace      string     `toml:"namespace" json:"namespace,omitempty"`
	KubeConfigPath string     `toml:"kubeconfig,omitempty" json:"kubeconfig,omitempty"`
	Svc            []Service  `toml:"svc" json:"services,omitempty"`
	Pods           []Pod      `toml:"pods" json:"pods,omitempty"`
	LabelSelectors []Selector `toml:"label-selectors" json:"label_selectors,omitempty"`
}

// Service describes a Service whose ready backing pods should be forwarded.
type Service struct {
	Name      string    `toml:"name" json:"name"`
	Ports     []PortMap `toml:"ports" json:"ports"`
	Namespace string    `toml:"namespace,omitempty" json:"namespace,omitempty"`
	Address   string    `toml:"address,omitempty" json:"address,omitempty"`
}

// Pod describes a Pod to forward directly.
type Pod struct {
	Name      string    `toml:"name" json:"name"`
	Ports     []PortMap `toml:"ports" json:"ports"`
	Namespace string    `toml:"namespace,omitempty" json:"namespace,omitempty"`
	Address   string    `toml:"address,omitempty" json:"address,omitempty"`
}

// Selector describes a label query whose first ready pod is forwarded.
type Selector struct {
	Label     string    `toml:"label" json:"label"`
	Ports     []PortMap `toml:"ports" json:"ports"`
	Namespace string    `toml:"namespace,omitempty" json:"namespace,omitempty"`
	Address   string    `toml:"address,omitempty" json:"address,omitempty"`
}

// PortMap maps a pod port in Source to a local port in Target, preserving the TOML field names.
type PortMap struct {
	Source string `toml:"source" json:"source"`
	Target string `toml:"target" json:"target"`
}

// TargetKind identifies a Kubernetes resource used to select a pod.
type TargetKind string

// Target kinds distinguish direct pod names, Service selectors, and label queries.
const (
	// TargetPod selects the configured pod name directly.
	TargetPod TargetKind = "pod"
	// TargetService uses a Service's selector to find ready pods.
	TargetService TargetKind = "service"
	// TargetSelector uses the configured Kubernetes label query.
	TargetSelector TargetKind = "selector"
)

// Target describes the configured resource used to find a forwarding pod.
type Target struct {
	Kind TargetKind
	Name string
}

// ValidateConfig rejects incomplete or invalid configuration before API calls begin.
func ValidateConfig(config Config) error {
	if len(config.Contexts) == 0 {
		return fmt.Errorf("config must define at least one context")
	}
	if err := validateAddress(config.DefaultAddress); err != nil {
		return fmt.Errorf("default_address: %w", err)
	}
	if err := validateContexts(config.Contexts); err != nil {
		return err
	}
	return validateListenerCollisions(config)
}

// validateContexts checks names for uniqueness and validates each context's entries.
func validateContexts(contexts []Context) error {
	seen := make(map[string]bool, len(contexts))
	for i, item := range contexts {
		if strings.TrimSpace(item.Name) == "" || seen[item.Name] {
			return fmt.Errorf("context %d must have a unique name", i+1)
		}
		seen[item.Name] = true
		if err := validateContext(item); err != nil {
			return fmt.Errorf("context %q: %w", item.Name, err)
		}
	}
	return nil
}

// validateContext checks inherited settings and every configured service.
func validateContext(item Context) error {
	if err := validateAddress(item.Address); err != nil {
		return fmt.Errorf("address: %w", err)
	}
	for _, entry := range item.Svc {
		if err := validateResource(entry.Name, entry.Address, entry.Ports); err != nil {
			return fmt.Errorf("service: %w", err)
		}
	}
	return validatePodsAndSelectors(item)
}

// validatePodsAndSelectors checks pod entries and selector entries in one context.
func validatePodsAndSelectors(item Context) error {
	for _, entry := range item.Pods {
		if err := validateResource(entry.Name, entry.Address, entry.Ports); err != nil {
			return fmt.Errorf("pod: %w", err)
		}
	}
	for _, entry := range item.LabelSelectors {
		if err := validateSelector(entry); err != nil {
			return err
		}
	}
	return nil
}

// validateSelector checks selector syntax before any Kubernetes request is made.
func validateSelector(entry Selector) error {
	if strings.TrimSpace(entry.Label) == "" {
		return fmt.Errorf("selector label must not be empty")
	}
	if _, err := labels.Parse(entry.Label); err != nil {
		return fmt.Errorf("selector %q: invalid label query: %w", entry.Label, err)
	}
	if err := validateResource(entry.Label, entry.Address, entry.Ports); err != nil {
		return fmt.Errorf("selector: %w", err)
	}
	return nil
}

// validateResource checks a configured resource's name, bind address, and ports.
func validateResource(name, address string, ports []PortMap) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name must not be empty")
	}
	if err := validateAddress(address); err != nil {
		return fmt.Errorf("address: %w", err)
	}
	return validatePorts(ports)
}

// validatePorts checks mappings and rejects duplicate local listeners.
func validatePorts(ports []PortMap) error {
	if len(ports) == 0 {
		return fmt.Errorf("at least one port mapping is required")
	}
	locals := make(map[int]bool, len(ports))
	for _, port := range ports {
		if err := validatePortPair(port); err != nil {
			return err
		}
		local, _ := strconv.Atoi(port.Target)
		if locals[local] {
			return fmt.Errorf("local port %d is configured more than once", local)
		}
		locals[local] = true
	}
	return nil
}

// validatePortPair checks both ends of a pod-to-local mapping.
func validatePortPair(port PortMap) error {
	if validPort(port.Source) && validPort(port.Target) {
		return nil
	}
	return fmt.Errorf("ports must be numeric values between 1 and 65535 (source %q, target %q)", port.Source, port.Target)
}

// validPort reports whether value is a valid TCP port number.
func validPort(value string) bool {
	port, err := strconv.Atoi(value)
	return err == nil && port > 0 && port <= 65535
}

// validateAddress accepts literal bind IPs and localhost.
func validateAddress(address string) error {
	if address == "" || address == "localhost" || net.ParseIP(address) != nil {
		return nil
	}
	return fmt.Errorf("must be an IP address or localhost, got %q", address)
}

// computeAddress returns the most specific non-empty configured bind address.
func computeAddress(entryAddr, ctxAddr, globalAddr string) string {
	for _, address := range []string{entryAddr, ctxAddr, globalAddr} {
		if address != "" {
			return address
		}
	}
	return defaultAddress
}
