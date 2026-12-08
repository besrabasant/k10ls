// SPDX-License-Identifier: MIT
// Version: 1.0.0

package internal

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Run starts all configured contexts and returns when cancellation is requested.
func Run(ctx context.Context, config *Config) error {
	return run(ctx, config, nil)
}

// RunWithReady calls onReady once for each configured forward after its local listener binds.
func RunWithReady(ctx context.Context, config *Config, onReady func()) error {
	return run(ctx, config, onReady)
}

func run(ctx context.Context, config *Config, onReady func()) error {
	var contexts sync.WaitGroup
	for i := range config.Contexts {
		item := config.Contexts[i]
		contexts.Add(1)
		go runContextWorker(ctx, &item, config, &contexts, onReady)
	}
	<-ctx.Done()
	contexts.Wait()
	return nil
}

// runContextWorker reports completion to Run after the context exits.
func runContextWorker(ctx context.Context, item *Context, config *Config, workers *sync.WaitGroup, onReady func()) {
	defer workers.Done()
	runContext(ctx, item, config, onReady)
}

// runContext logs a setup error without stopping other configured contexts.
func runContext(ctx context.Context, item *Context, config *Config, onReady func()) {
	if err := Portforward(ctx, item, config, onReady); err != nil && ctx.Err() == nil {
		logrus.Errorf("context %q stopped: %v", item.Name, err)
	}
}

// Portforward starts the configured forwards for one Kubernetes context.
func Portforward(ctx context.Context, item *Context, config *Config, onReady func()) error {
	client, restConfig, err := getKubeClient(item.Name, item.KubeConfigPath, config.GlobalKubeConfig)
	if err != nil {
		return err
	}
	logrus.Infof("Processing context: %s", item.Name)
	var forwards sync.WaitGroup
	startContextForwards(ctx, client, restConfig, item, config, &forwards, onReady)
	<-ctx.Done()
	forwards.Wait()
	return nil
}

// startContextForwards starts each resource loop with inherited namespace settings.
func startContextForwards(ctx context.Context, client *kubernetes.Clientset, cfg *rest.Config, item *Context, config *Config, forwards *sync.WaitGroup, onReady func()) {
	namespace := item.Namespace
	if namespace == "" {
		namespace = defaultNamespace
	}
	startServiceForwards(ctx, client, cfg, item, config, namespace, forwards, onReady)
	startPodForwards(ctx, client, cfg, item, config, namespace, forwards, onReady)
	startSelectorForwards(ctx, client, cfg, item, config, namespace, forwards, onReady)
}

// startServiceForwards starts reconnecting forwards for configured Services.
func startServiceForwards(ctx context.Context, client *kubernetes.Clientset, cfg *rest.Config, item *Context, config *Config, namespace string, forwards *sync.WaitGroup, onReady func()) {
	for _, service := range item.Svc {
		resourceNamespace := namespaceOr(service.Namespace, namespace)
		address := computeAddress(service.Address, item.Address, config.DefaultAddress)
		startConfiguredForward(ctx, client, cfg, item.Name, resourceNamespace, Target{TargetService, service.Name}, service.Ports, address, forwards, onReady)
	}
}

// startPodForwards starts reconnecting forwards for configured Pods.
func startPodForwards(ctx context.Context, client *kubernetes.Clientset, cfg *rest.Config, item *Context, config *Config, namespace string, forwards *sync.WaitGroup, onReady func()) {
	for _, pod := range item.Pods {
		resourceNamespace := namespaceOr(pod.Namespace, namespace)
		address := computeAddress(pod.Address, item.Address, config.DefaultAddress)
		startConfiguredForward(ctx, client, cfg, item.Name, resourceNamespace, Target{TargetPod, pod.Name}, pod.Ports, address, forwards, onReady)
	}
}

// startSelectorForwards starts reconnecting forwards for configured label queries.
func startSelectorForwards(ctx context.Context, client *kubernetes.Clientset, cfg *rest.Config, item *Context, config *Config, namespace string, forwards *sync.WaitGroup, onReady func()) {
	for _, selector := range item.LabelSelectors {
		resourceNamespace := namespaceOr(selector.Namespace, namespace)
		address := computeAddress(selector.Address, item.Address, config.DefaultAddress)
		startConfiguredForward(ctx, client, cfg, item.Name, resourceNamespace, Target{TargetSelector, selector.Label}, selector.Ports, address, forwards, onReady)
	}
}

// startConfiguredForward tracks one resource loop so shutdown can wait for it.
func startConfiguredForward(ctx context.Context, client *kubernetes.Clientset, cfg *rest.Config, contextName, namespace string, target Target, ports []PortMap, address string, forwards *sync.WaitGroup, onReady func()) {
	forwards.Add(1)
	var readyOnce sync.Once
	notifyReady := func() {
		if onReady != nil {
			readyOnce.Do(onReady)
		}
	}
	go func() {
		defer forwards.Done()
		maintainPortForward(ctx, client, cfg, contextName, namespace, target, ports, address, notifyReady)
	}()
}

// namespaceOr applies the context namespace when an entry omits one.
func namespaceOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// getKubeClient constructs a Kubernetes client and its REST configuration.
func getKubeClient(contextName, contextKubeConfig, globalKubeConfig string) (*kubernetes.Clientset, *rest.Config, error) {
	config, err := loadRESTConfig(contextName, contextKubeConfig, globalKubeConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, nil, fmt.Errorf("create Kubernetes client: %w", err)
	}
	return client, config, nil
}

// loadRESTConfig resolves an explicit, global, or in-cluster Kubernetes config.
func loadRESTConfig(contextName, contextKubeConfig, globalKubeConfig string) (*rest.Config, error) {
	path := contextKubeConfig
	if path == "" {
		path = globalKubeConfig
	}
	if path == "" {
		return rest.InClusterConfig()
	}
	rules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: path}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: contextName}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
}

// maintainPortForward reselects a ready target pod and retries with bounded backoff.
func maintainPortForward(ctx context.Context, client *kubernetes.Clientset, cfg *rest.Config, contextName, namespace string, target Target, ports []PortMap, address string, onReady func()) {
	portArgs := makePortArgs(ports)
	for attempt := 0; ctx.Err() == nil; attempt++ {
		podName, err := resolvePodName(ctx, client, namespace, target)
		if err == nil {
			err = startPortForward(ctx, cfg, contextName, namespace, podName, address, portArgs, onReady)
		}
		logRetryError(target, podName, err)
		if !waitRetry(ctx, retryDelay(attempt)) {
			return
		}
	}
}

// makePortArgs converts config mappings to the local:pod form used by client-go.
func makePortArgs(ports []PortMap) []string {
	args := make([]string, len(ports))
	for i, port := range ports {
		args[i] = fmt.Sprintf("%s:%s", port.Target, port.Source)
	}
	return args
}

// logRetryError reports a failed selection or forwarding attempt.
func logRetryError(target Target, podName string, err error) {
	if err != nil {
		logrus.Errorf("port-forward for %s %q (pod %q): %v", target.Kind, target.Name, podName, err)
	}
}

// waitRetry waits for a retry delay or exits promptly when canceled.
func waitRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
