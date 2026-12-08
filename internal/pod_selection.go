// SPDX-License-Identifier: MIT
// Version: 1.0.0

package internal

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// resolvePodName returns the named pod or the first ready pod matching a target.
func resolvePodName(ctx context.Context, client kubernetes.Interface, namespace string, target Target) (string, error) {
	if target.Kind == TargetPod {
		return readyNamedPod(ctx, client, namespace, target.Name)
	}
	if target.Kind == TargetService {
		return readyServicePod(ctx, client, namespace, target.Name)
	}
	selector, err := selectorForTarget(target)
	if err != nil {
		return "", err
	}
	pods, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	return firstReadyPod(pods, err)
}

// selectorForTarget returns the configured label query for a selector target.
func selectorForTarget(target Target) (string, error) {
	switch target.Kind {
	case TargetSelector:
		return target.Name, nil
	default:
		return "", fmt.Errorf("unsupported target kind %q", target.Kind)
	}
}

// serviceSelector converts a Service's pod selector into a Kubernetes label query.
func readyServicePod(ctx context.Context, client kubernetes.Interface, namespace, name string) (string, error) {
	_, err := client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get service %q: %w", name, err)
	}
	slices, err := client.DiscoveryV1().EndpointSlices(namespace).List(ctx, metav1.ListOptions{LabelSelector: "kubernetes.io/service-name=" + name})
	if err != nil {
		return "", fmt.Errorf("list endpoints for service %q: %w", name, err)
	}
	return firstReadyEndpointPod(slices, namespace, name)
}

// firstReadyEndpointPod selects a ready Pod target from a Service EndpointSlice.
func firstReadyEndpointPod(slices *discoveryv1.EndpointSliceList, namespace, service string) (string, error) {
	for _, slice := range slices.Items {
		for _, endpoint := range slice.Endpoints {
			if endpointIsReady(endpoint) && endpoint.TargetRef != nil && endpoint.TargetRef.Kind == "Pod" && endpoint.TargetRef.Name != "" && (endpoint.TargetRef.Namespace == "" || endpoint.TargetRef.Namespace == namespace) {
				return endpoint.TargetRef.Name, nil
			}
		}
	}
	return "", fmt.Errorf("no ready pod endpoints for service %q", service)
}

// endpointIsReady follows nil readiness semantics and avoids forwarding to terminating endpoints.
func endpointIsReady(endpoint discoveryv1.Endpoint) bool {
	if endpoint.Conditions.Terminating != nil && *endpoint.Conditions.Terminating {
		return false
	}
	if endpoint.Conditions.Ready == nil {
		return true
	}
	return *endpoint.Conditions.Ready
}

// readyNamedPod verifies a configured pod exists and is ready before forwarding.
func readyNamedPod(ctx context.Context, client kubernetes.Interface, namespace, name string) (string, error) {
	pod, err := client.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get pod %q: %w", name, err)
	}
	if !podReady(pod) {
		return "", fmt.Errorf("pod %q is not ready", name)
	}
	return pod.Name, nil
}

// firstReadyPod chooses the first ready item from a Kubernetes pod list.
func firstReadyPod(pods *corev1.PodList, err error) (string, error) {
	if err != nil {
		return "", fmt.Errorf("list matching pods: %w", err)
	}
	for _, pod := range pods.Items {
		if podReady(&pod) {
			return pod.Name, nil
		}
	}
	return "", fmt.Errorf("no ready pods match the configured target")
}

// podReady excludes pods that are stopping or have not passed their readiness probe.
func podReady(pod *corev1.Pod) bool {
	if pod.DeletionTimestamp != nil || pod.Status.Phase != corev1.PodRunning {
		return false
	}
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// retryDelay doubles between attempts and never exceeds retryMaximum.
func retryDelay(attempt int) time.Duration {
	delay := retryStart
	for range min(attempt, 8) {
		delay *= 2
	}
	return min(delay, retryMaximum)
}
