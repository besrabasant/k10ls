// SPDX-License-Identifier: MIT
// Version: 1.0.0

package internal

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// resolvePodName returns the named pod or the first ready pod matching a target.
func resolvePodName(ctx context.Context, client *kubernetes.Clientset, namespace string, target Target) (string, error) {
	if target.Kind == TargetPod {
		return readyNamedPod(ctx, client, namespace, target.Name)
	}
	selector, err := selectorForTarget(ctx, client, namespace, target)
	if err != nil {
		return "", err
	}
	pods, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	return firstReadyPod(pods, err)
}

// selectorForTarget resolves the selector associated with a Service or label query.
func selectorForTarget(ctx context.Context, client *kubernetes.Clientset, namespace string, target Target) (string, error) {
	switch target.Kind {
	case TargetSelector:
		return target.Name, nil
	case TargetService:
		return serviceSelector(ctx, client, namespace, target.Name)
	default:
		return "", fmt.Errorf("unsupported target kind %q", target.Kind)
	}
}

// serviceSelector converts a Service's pod selector into a Kubernetes label query.
func serviceSelector(ctx context.Context, client *kubernetes.Clientset, namespace, name string) (string, error) {
	service, err := client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get service %q: %w", name, err)
	}
	if len(service.Spec.Selector) == 0 {
		return "", fmt.Errorf("service %q has no pod selector", name)
	}
	parsed, err := metav1.LabelSelectorAsSelector(&metav1.LabelSelector{MatchLabels: service.Spec.Selector})
	if err != nil {
		return "", fmt.Errorf("convert service %q selector: %w", name, err)
	}
	return parsed.String(), nil
}

// readyNamedPod verifies a configured pod exists and is ready before forwarding.
func readyNamedPod(ctx context.Context, client *kubernetes.Clientset, namespace, name string) (string, error) {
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
