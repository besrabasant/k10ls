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

// TestComputeAddressDefaultsToLoopback verifies an unspecified bind is private.
func TestComputeAddressDefaultsToLoopback(t *testing.T) {
	if got := computeAddress("", "", ""); got != "127.0.0.1" {
		t.Fatalf("computeAddress() = %q, want 127.0.0.1", got)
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
