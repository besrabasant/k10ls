// SPDX-License-Identifier: MIT
// Version: 1.0.0

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/BurntSushi/toml"
	"github.com/besrabasant/k10ls/pkg/forwarder"
	"github.com/sirupsen/logrus"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	klog "k8s.io/klog/v2"
)

func init() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true, ForceColors: true})
	klog.InitFlags(nil)
	klog.LogToStderr(false)
	klog.SetOutput(io.Discard)
	utilruntime.ErrorHandlers = []utilruntime.ErrorHandler{
		func(_ context.Context, err error, message string, _ ...interface{}) {
			if err != nil {
				logrus.Debugf("%s: %v", message, err)
			}
		},
	}
}

// main reports startup or configuration failures with a nonzero exit status.
func main() {
	if err := run(); err != nil {
		logrus.Error(err)
		os.Exit(1)
	}
}

// run loads configuration and serves forwards until an operating-system signal arrives.
func run() error {
	configPath := flag.String("config", "config.toml", "Path to the config file")
	flag.Parse()
	config, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return forwarder.Run(ctx, config)
}

// loadConfig decodes TOML, fills defaults, and validates all configured forwards.
func loadConfig(configPath string) (forwarder.Config, error) {
	var config forwarder.Config
	if _, err := toml.DecodeFile(configPath, &config); err != nil {
		return config, fmt.Errorf("read TOML config: %w", err)
	}
	if err := setDefaultKubeconfig(&config); err != nil {
		return config, err
	}
	return config, forwarder.ValidateConfig(config)
}

// setDefaultKubeconfig uses the standard per-user kubeconfig when none is configured.
func setDefaultKubeconfig(config *forwarder.Config) error {
	if config.GlobalKubeConfig != "" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home directory: %w", err)
	}
	config.GlobalKubeConfig = filepath.Join(home, ".kube", "config")
	return nil
}
