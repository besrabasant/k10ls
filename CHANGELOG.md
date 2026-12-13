# Changelog

Notable changes to k10ls are recorded here. Dates use the release date, and each version links to its GitHub release.

## [1.2.1](https://github.com/besrabasant/k10ls/releases/tag/v1.2.1) - 2026-12-13

### Security
- Require Go 1.26.12 or later for module builds and use Go 1.27.5 for CI and release builds to include current standard-library security fixes.
- Update `golang.org/x/net` to v0.64.0 and `golang.org/x/oauth2` to v0.36.0; update the plugin module's `golang.org/x/net` to v0.64.0.

## [1.2.0](https://github.com/besrabasant/k10ls/releases/tag/v1.2.0) - 2026-12-08

### Added
- Expose a cancellable Go forwarding API with listener-readiness reporting for integrations.
- Add a standalone sshtm plugin executable that manages Kubernetes forwards through tunnel lifecycle hooks.

### Changed
- Default port-forward listeners to `0.0.0.0` so they bind on all network interfaces.
- Read sshtm plugin settings from TOML (`k10ls.toml`) instead of JSON.
- Publish platform-specific sshtm plugin binaries with the CLI release assets.

### Security
- Update vulnerable HTTP/2, SPDY, WebSocket, and Unicode text dependencies.
- Cancel Kubernetes forwarding startup when the matching SSH tunnel stops.

### Fixed
- Treat EndpointSlice entries with an omitted `ready` condition according to Kubernetes semantics.
- Reject conflicting local listeners across configured resources before starting forwards.
- Validate configuration in the public blocking `Run` API.

## [1.1.5](https://github.com/besrabasant/k10ls/releases/tag/v1.1.5) - 2026-12-08

### Security
- Bind port-forwards to `127.0.0.1` by default to avoid exposing local listeners on every network interface. An explicit address can still opt into another interface.

### Fixed
- Resolve Service forwards from ready, same-namespace Pod targets reported by EndpointSlices, rather than selecting any ready Pod that matches the Service selector.

### Packaging
- Publish Linux amd64, Windows amd64, and universal macOS release assets with a `SHA256SUMS` file.
- Add a source-built Arch Linux package recipe (`PKGBUILD` and `.SRCINFO`).

## [1.1.4](https://github.com/besrabasant/k10ls/releases/tag/v1.1.4) - 2026-12-07

### Added
- Retry port-forward setup and reconnect to a newly selected Pod after failures, using bounded backoff.
- Stop forwarding workers cleanly when the application is cancelled.
- Validate configuration before starting Kubernetes API requests.

### Documentation
- Expand the configuration guide and clarify how source and target ports map between a Pod and the local machine.

## [1.1.3](https://github.com/besrabasant/k10ls/releases/tag/v1.1.3) - 2025-11-01

### Fixed
- Correct the local-to-Pod port mapping direction for configured forwards.

## [1.1.2](https://github.com/besrabasant/k10ls/releases/tag/v1.1.2) - 2025-06-18

### Changed
- Add color formatting to log output for easier scanning.

## [1.1.1](https://github.com/besrabasant/k10ls/releases/tag/v1.1.1) - 2025-06-18

### Fixed
- Reduce noisy Kubernetes runtime error output.

## [1.1.0](https://github.com/besrabasant/k10ls/releases/tag/v1.1.0) - 2025-06-17

### Added
- Use the Kubernetes Go client for native port-forwarding.
- Select kubeconfig contexts for forwards.
- Log an equivalent `kubectl port-forward` command when a forward starts.

## [1.0.0](https://github.com/besrabasant/k10ls/releases/tag/v1.0.0) - 2025-01-31

### Added
- Initial release with TOML configuration, Pod and Service forwards, label selectors, and builds for Linux, macOS, and Windows.
