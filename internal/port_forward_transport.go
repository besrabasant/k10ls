// SPDX-License-Identifier: MIT
// Version: 1.0.0

package internal

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/logrusorgru/aurora/v4"
	"github.com/sirupsen/logrus"
	"k8s.io/apimachinery/pkg/util/httpstream"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
)

// startPortForward runs one forward until its context is canceled or the stream fails.
func startPortForward(ctx context.Context, cfg *rest.Config, contextName, namespace, podName, address string, ports []string, onReady func()) error {
	dialer, err := newPortForwardDialer(cfg, namespace, podName)
	if err != nil {
		return err
	}
	return forwardUntilStopped(ctx, dialer, contextName, namespace, podName, address, ports, onReady)
}

// newPortForwardDialer builds the authenticated SPDY transport for one pod.
func newPortForwardDialer(cfg *rest.Config, namespace, podName string) (httpstream.Dialer, error) {
	transport, upgrader, err := spdy.RoundTripperFor(cfg)
	if err != nil {
		return nil, err
	}
	endpoint, err := portForwardURL(cfg.Host, namespace, podName)
	if err != nil {
		return nil, err
	}
	return spdy.NewDialer(upgrader, &http.Client{Transport: transport}, "POST", endpoint), nil
}

// portForwardURL builds the Kubernetes API endpoint for a pod tunnel.
func portForwardURL(host, namespace, podName string) (*url.URL, error) {
	endpoint, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("parse Kubernetes API URL: %w", err)
	}
	if endpoint.Scheme == "" {
		endpoint.Scheme = "https"
	}
	if endpoint.Host == "" {
		return nil, fmt.Errorf("Kubernetes API URL has no host")
	}
	endpoint.Path = fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/portforward", url.PathEscape(namespace), url.PathEscape(podName))
	return endpoint, nil
}

// forwardUntilStopped wires context cancellation into client-go's stop channel.
func forwardUntilStopped(ctx context.Context, dialer httpstream.Dialer, contextName, namespace, podName, address string, ports []string, onReady func()) error {
	stop := make(chan struct{})
	finished := make(chan struct{})
	ready := make(chan struct{})
	go stopWhenCanceled(ctx, stop, finished)
	pf, err := portforward.NewOnAddresses(dialer, []string{address}, ports, stop, ready, io.Discard, io.Discard)
	if err != nil {
		close(finished)
		return err
	}
	go logWhenReady(ready, finished, contextName, namespace, podName, address, ports, onReady)
	err = pf.ForwardPorts()
	close(finished)
	return err
}

// stopWhenCanceled closes the port-forward stop signal once its context ends.
func stopWhenCanceled(ctx context.Context, stop, finished chan struct{}) {
	select {
	case <-ctx.Done():
		close(stop)
	case <-finished:
	}
}

// logWhenReady reports tunnel details only after client-go marks it ready.
func logWhenReady(ready, finished <-chan struct{}, contextName, namespace, podName, address string, ports []string, onReady func()) {
	select {
	case <-ready:
		if onReady != nil {
			onReady()
		}
		logForwardStarted(contextName, namespace, podName, address, ports)
	case <-finished:
	}
}

// logForwardStarted reports the active port mapping and its kubectl equivalent.
func logForwardStarted(contextName, namespace, podName, address string, ports []string) {
	logrus.Info(aurora.Green(fmt.Sprintf("Started port-forward for pod %s on %v", podName, ports)))
	equivalent := fmt.Sprintf("kubectl --context %s -n %s port-forward pod/%s %s --address %s", contextName, namespace, podName, strings.Join(ports, " "), address)
	logrus.Infof("Equivalent kubectl command: %s", equivalent)
}
