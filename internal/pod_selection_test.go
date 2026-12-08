// SPDX-License-Identifier: MIT
// Version: 1.0.0

package internal

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// TestComputeAddressDefaultsToAllInterfaces verifies the default bind address.
func TestComputeAddressDefaultsToAllInterfaces(t *testing.T) {
	if got := computeAddress("", "", ""); got != "0.0.0.0" {
		t.Fatalf("computeAddress() = %q, want 0.0.0.0", got)
	}
}

// TestResolvePodNameUsesReadyServiceEndpoints verifies selector matches cannot bypass endpoint readiness.
func TestResolvePodNameUsesReadyServiceEndpoints(t *testing.T) {
	ready := true
	notReady := false
	service := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "web"}}}
	slice := &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Labels: map[string]string{"kubernetes.io/service-name": "web"}}, Endpoints: []discoveryv1.Endpoint{
		{Conditions: discoveryv1.EndpointConditions{Ready: &notReady}, TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "stale"}},
		{Conditions: discoveryv1.EndpointConditions{Ready: &ready}, TargetRef: &corev1.ObjectReference{Kind: "Pod", Namespace: "other", Name: "foreign"}},
		{Conditions: discoveryv1.EndpointConditions{Ready: &ready}, TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "serving"}},
	}}
	client := fake.NewSimpleClientset(service, slice)
	got, err := resolvePodName(context.Background(), client, "default", Target{Kind: TargetService, Name: "web"})
	if err != nil || got != "serving" {
		t.Fatalf("resolvePodName() = (%q, %v), want (serving, nil)", got, err)
	}
}

// TestResolvePodNameRejectsSelectorOnlyServicePods checks unready endpoint fallback is forbidden.
func TestResolvePodNameRejectsSelectorOnlyServicePods(t *testing.T) {
	notReady := false
	service := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "web"}}}
	slice := &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Labels: map[string]string{"kubernetes.io/service-name": "web"}}, Endpoints: []discoveryv1.Endpoint{{Conditions: discoveryv1.EndpointConditions{Ready: &notReady}, TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "starting"}}}}
	client := fake.NewSimpleClientset(service, slice)
	if _, err := resolvePodName(context.Background(), client, "default", Target{Kind: TargetService, Name: "web"}); err == nil {
		t.Fatal("resolvePodName() succeeded with no ready endpoint")
	}
}

// TestFirstReadyEndpointPodTreatsMissingReadyAsReady follows EndpointSlice nil semantics.
func TestFirstReadyEndpointPodTreatsMissingReadyAsReady(t *testing.T) {
	slices := &discoveryv1.EndpointSliceList{Items: []discoveryv1.EndpointSlice{{Endpoints: []discoveryv1.Endpoint{{TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "unknown-ready"}}}}}}
	got, err := firstReadyEndpointPod(slices, "default", "web")
	if err != nil || got != "unknown-ready" {
		t.Fatalf("firstReadyEndpointPod() = (%q, %v), want (unknown-ready, nil)", got, err)
	}
}

// TestFirstReadyEndpointPodSkipsTerminatingEndpoints avoids forwarding during pod shutdown.
func TestFirstReadyEndpointPodSkipsTerminatingEndpoints(t *testing.T) {
	terminating := true
	slices := &discoveryv1.EndpointSliceList{Items: []discoveryv1.EndpointSlice{{Endpoints: []discoveryv1.Endpoint{
		{Conditions: discoveryv1.EndpointConditions{Terminating: &terminating}, TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "terminating"}},
		{TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "ready-unknown"}},
	}}}}
	got, err := firstReadyEndpointPod(slices, "default", "web")
	if err != nil || got != "ready-unknown" {
		t.Fatalf("firstReadyEndpointPod() = (%q, %v), want (ready-unknown, nil)", got, err)
	}
}

// TestValidateConfigRejectsCollidingLocalListeners checks conflicts across resources.
func TestValidateConfigRejectsCollidingLocalListeners(t *testing.T) {
	config := Config{Contexts: []Context{{Name: "cluster", Svc: []Service{
		{Name: "first", Ports: []PortMap{{Source: "80", Target: "8080"}}},
		{Name: "second", Ports: []PortMap{{Source: "81", Target: "8080"}}},
	}}}}
	if err := ValidateConfig(config); err == nil {
		t.Fatal("ValidateConfig() accepted duplicate local listeners")
	}
}

// TestValidateConfigRejectsRepeatedLocalhostListeners catches hostname bind conflicts.
func TestValidateConfigRejectsRepeatedLocalhostListeners(t *testing.T) {
	config := Config{Contexts: []Context{{Name: "cluster", Svc: []Service{
		{Name: "first", Address: "localhost", Ports: []PortMap{{Source: "80", Target: "8080"}}},
		{Name: "second", Address: "localhost", Ports: []PortMap{{Source: "81", Target: "8080"}}},
	}}}}
	if err := ValidateConfig(config); err == nil {
		t.Fatal("ValidateConfig() accepted repeated localhost listeners")
	}
}

// TestValidateConfigAllowsDisjointLocalListeners preserves explicit per-interface binds.
func TestValidateConfigAllowsDisjointLocalListeners(t *testing.T) {
	config := Config{Contexts: []Context{{Name: "cluster", Svc: []Service{
		{Name: "first", Address: "127.0.0.1", Ports: []PortMap{{Source: "80", Target: "8080"}}},
		{Name: "second", Address: "127.0.0.2", Ports: []PortMap{{Source: "81", Target: "8080"}}},
	}}}}
	if err := ValidateConfig(config); err != nil {
		t.Fatalf("ValidateConfig() rejected disjoint listeners: %v", err)
	}
}
