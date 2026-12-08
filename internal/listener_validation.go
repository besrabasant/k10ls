// SPDX-License-Identifier: MIT
// Version: 1.0.0

package internal

import (
	"fmt"
	"net"
)

const (
	// ipv4LocalhostAddress is the IPv4 address included by localhost binds.
	ipv4LocalhostAddress = "127.0.0.1"
	// ipv6LocalhostAddress is the IPv6 address included by localhost binds.
	ipv6LocalhostAddress = "::1"
)

// localListener records one host-side port requested by a configured resource.
type localListener struct {
	address  string
	port     string
	resource string
}

// validateListenerCollisions rejects local listeners that cannot bind together.
func validateListenerCollisions(config Config) error {
	listeners := configuredListeners(config)
	for index, listener := range listeners {
		if err := validateListenerAgainstEarlier(listeners[:index], listener); err != nil {
			return err
		}
	}
	return nil
}

// configuredListeners resolves inherited bind addresses for every configured port.
func configuredListeners(config Config) []localListener {
	var listeners []localListener
	for _, item := range config.Contexts {
		listeners = appendContextListeners(listeners, item, config.DefaultAddress)
	}
	return listeners
}

// appendContextListeners collects listeners from each resource kind in a context.
func appendContextListeners(listeners []localListener, item Context, defaultAddress string) []localListener {
	listeners = appendServiceListeners(listeners, item, defaultAddress)
	listeners = appendPodListeners(listeners, item, defaultAddress)
	return appendSelectorListeners(listeners, item, defaultAddress)
}

// appendServiceListeners collects host ports configured for Services.
func appendServiceListeners(listeners []localListener, item Context, defaultAddress string) []localListener {
	for _, resource := range item.Svc {
		address := computeAddress(resource.Address, item.Address, defaultAddress)
		listeners = appendConfiguredPorts(listeners, resource.Name, address, resource.Ports)
	}
	return listeners
}

// appendPodListeners collects host ports configured for named Pods.
func appendPodListeners(listeners []localListener, item Context, defaultAddress string) []localListener {
	for _, resource := range item.Pods {
		address := computeAddress(resource.Address, item.Address, defaultAddress)
		listeners = appendConfiguredPorts(listeners, resource.Name, address, resource.Ports)
	}
	return listeners
}

// appendSelectorListeners collects host ports configured for label selectors.
func appendSelectorListeners(listeners []localListener, item Context, defaultAddress string) []localListener {
	for _, resource := range item.LabelSelectors {
		address := computeAddress(resource.Address, item.Address, defaultAddress)
		listeners = appendConfiguredPorts(listeners, resource.Label, address, resource.Ports)
	}
	return listeners
}

// appendConfiguredPorts adds the resolved target port for each resource mapping.
func appendConfiguredPorts(listeners []localListener, resource, address string, ports []PortMap) []localListener {
	for _, port := range ports {
		listeners = append(listeners, localListener{address: address, port: port.Target, resource: resource})
	}
	return listeners
}

// validateListenerAgainstEarlier checks a listener against previously collected binds.
func validateListenerAgainstEarlier(earlier []localListener, current localListener) error {
	for _, previous := range earlier {
		if current.port == previous.port && bindAddressesOverlap(current.address, previous.address) {
			return fmt.Errorf("local port %s is configured for overlapping listeners %q and %q", current.port, previous.resource, current.resource)
		}
	}
	return nil
}

// bindAddressesOverlap checks whether two bind strings can claim the same host socket.
func bindAddressesOverlap(left, right string) bool {
	if left == "localhost" {
		return addressOverlapsLocalhost(right)
	}
	if right == "localhost" {
		return addressOverlapsLocalhost(left)
	}
	return ipAddressesOverlap(net.ParseIP(left), net.ParseIP(right))
}

// addressOverlapsLocalhost checks whether a bind also claims an address in localhost.
func addressOverlapsLocalhost(address string) bool {
	if address == "localhost" {
		return true
	}
	ip := net.ParseIP(address)
	return ip != nil && (ip.IsUnspecified() || ip.Equal(net.ParseIP(ipv4LocalhostAddress)) || ip.Equal(net.ParseIP(ipv6LocalhostAddress)))
}

// ipAddressesOverlap checks equality and wildcard-address conflicts for valid IPs.
func ipAddressesOverlap(left, right net.IP) bool {
	if left.Equal(right) {
		return true
	}
	return wildcardAddressOverlaps(left, right)
}

// wildcardAddressOverlaps applies conservative IPv4 and dual-stack wildcard rules.
func wildcardAddressOverlaps(left, right net.IP) bool {
	if left.IsUnspecified() {
		return left.To4() == nil || right.To4() != nil
	}
	if right.IsUnspecified() {
		return right.To4() == nil || left.To4() != nil
	}
	return false
}
