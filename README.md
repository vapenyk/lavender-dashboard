# Lavender Dashboard

A small, self-hosted applications dashboard for a Linux home server. Built for an ARM64 Redmi Note 7 running Nura, but suitable for any Docker host with Arcane.


## Features

- Discover containers from Arcane automatically, including their status, Compose project, icon, published ports, and available resource samples.
- Open applications via the local network, Tailscale MagicDNS, or Cloudflare Tunnel.
- Discover public hostnames from the local cloudflared connector, with optional Cloudflare API fallback.
- View host CPU, per-core load and frequency, available memory, swap, storage, temperature, battery status (where available), and uptime.
- Inspect live per-container CPU, RAM, network and disk activity, process counts, and recorded CPU/RAM history in the Resources view.
- Live updates via server-sent events, responsive layout, search, and remembered theme.
- One executable and one container. Go serves embedded HTML, CSS, and Alpine.js; the frontend has no build step or runtime dependency on a CDN.

## Quick start

Requirements: Docker Engine, Compose, and a running Arcane instance. Public container images are built by GitHub Actions for Linux amd64 and arm64. In Arcane, create a scoped API key with `environments:list`, `containers:list`, and `containers:read` permissions. The dashboard uses the same read-only key for container metadata, live container metrics, and recorded metric history.

```sh
git clone https://github.com/vapenyk/lavender-dashboard.git
cd lavender-dashboard
cp .env.example .env
chmod 600 .env
```

Set the following values in `.env`:

| Setting | Purpose |
| --- | --- |
| `ARCANE_URL` | URL reachable from the dashboard container. The default uses the Docker host gateway. |
| `ARCANE_API_KEY` | Scoped Arcane key. |
| `ARCANE_AGENT_ID` | Optional environment ID. The local Docker environment is selected automatically when available. |
| `DASHBOARD_NAME` | Display name of the server. |
| `LAN_HOST` | Local hostname or IP used for alternative LAN links. |
| `TAILSCALE_HOST` | MagicDNS name or Tailscale IP used for alternative tailnet links. |

Keep `.env` private. Start the dashboard:

```sh
docker compose up -d
```

Open `http://YOUR_SERVER:8090`. The default port can be changed with `DASHBOARD_PORT` in `.env` (set it to 80 to use the hostname without a port).

The stable image is `ghcr.io/vapenyk/lavender-dashboard:latest`. To select a different channel, set `DASHBOARD_IMAGE` in `.env`. Update an existing installation with:

```sh
docker compose pull
docker compose up -d
```

Arcane can also manage updates to the registry image directly.

## Cloudflare Tunnel discovery

The dashboard can read the active ingress configuration directly from a running cloudflared connector through its internal metrics server's `/config` endpoint. This works with remotely managed tunnels and requires no Cloudflare API token.

Join the same Docker network as cloudflared by copying the included override:

```sh
cp compose.cloudflared.yaml compose.override.yaml
# If needed, set CLOUDFLARED_NETWORK to the existing network name in .env.
docker compose up -d
```

By default the override uses the existing external network named `tunnel`. The dashboard discovers running cloudflared containers and their private addresses through Arcane, then probes the standard internal metrics ports 20241–20245. For a custom metrics address, set `CLOUDFLARED_URL` (for example, `http://cloudflared:20241`). Keep the metrics server on the private Docker network.

For a connector on another host or an inaccessible metrics endpoint, the Cloudflare API remains an optional fallback. Create a scoped API token with **Cloudflare Tunnel Read**, then set `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN` in `.env`. Optionally set `CLOUDFLARE_TUNNEL_ID` to query one tunnel. The footer shows which source is connected.

Both discovery methods match HTTP(S) origins to container names, Compose service names, network aliases, and known host port mappings. Public URLs are added automatically. Ambiguous matches are skipped; credentials remain on the server.

When accessing the dashboard via a public domain, it prefers publicly available application links. Local and Tailscale connections prefer the host through which the dashboard was opened. The access selector can override this behavior. Private-only services gain a public link when they are published through a tunnel.

## Automatic icons and optional overrides

Arcane's icon metadata and `com.getarcaneapp.arcane.icon` labels are used first. The dashboard then tries the [selfh.st icon catalog](https://selfh.st/icons/) using the image name. Catalog icons are cached by the Go server.

Services with published TCP ports get links automatically. Internal services remain visible with status information. Host-network services have no Docker-published port mapping, so the dashboard includes a known Tailscale Web port (5252) and supports optional overrides:

```yaml
labels:
  lavender.name: "My App"
  lavender.port: "8080"
  lavender.scheme: "https"
  lavender.public-url: "https://app.example.com"
  lavender.hidden: "true" # only when you want to hide this service
```

Use only the labels needed for an exceptional service. Standard applications require no extra metadata. The dashboard itself is hidden from its own application list by default.

## Architecture

```text
Browser (Alpine.js + CSS)
        | HTTP + SSE
Lavender Dashboard (Go)
        |---- Arcane API (scoped read-only key)
        |---- cloudflared /config (private Docker network)
        |---- Cloudflare API (optional fallback)
        |---- selfh.st icon catalog (cached)
        +---- Linux /proc (host statistics)
```

Application state is cached in memory and refreshed about every five seconds. A persistent Arcane WebSocket subscription supplies live resource measurements for running containers. If the stream is unavailable, the dashboard falls back to recorded Arcane metrics and labels them as historical samples. The Resources view queries recorded history on demand for the selected container and time range. CPU is reported using Docker's convention of 100% per logical core; host CPU is displayed as an average over all active cores.

Host model, CPU identification, core count, OS, kernel, sensor names and frequencies are discovered from Linux's procfs/sysfs and host OS metadata. The read-only bind mounts in Compose expose host sysfs and OS release information. Missing sensors and unsupported hardware fields are shown as unavailable.

Cloudflare routes refresh once per minute, using the local connector first. Discovery failures preserve the previous successful application list and show the connection state in the UI.

Run on a private LAN or tailnet. If publishing the dashboard to the internet, put an authenticated access layer in front of it. The dashboard has no built-in login in the current version. It exposes metadata and links, and its API keys never leave the backend. It does not need a Docker socket mount.

## Development

The standard Go toolchain (Go 1.26 or newer) performs the only build step. The frontend is embedded directly in the binary.

```sh
go test ./...
go vet ./...
go build -o dashboard .
```

For ARM64:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dashboard .
```

The Dockerfile cross-compiles a static Go binary for the target architecture on the build host and copies it into a scratch image with CA certificates required for HTTPS. The container runs as an unprivileged user with a read-only filesystem.

To build from source locally instead of pulling the published image, use the included build override:

```sh
docker compose -f compose.yaml -f compose.build.yaml up -d --build
```

Include `-f compose.override.yaml` as well if you have enabled the local cloudflared network override.

Alpine.js CSP build 3.17.6 is vendored under `web/vendor`, with its MIT license. The application is licensed under MIT.

## Release channels

GitHub Actions tests the Go code and checks the frontend JavaScript before publishing. Images are published to GitHub Container Registry with these tags:

| Tag | Meaning |
| --- | --- |
| `edge` | Most recent successful build from `main`. |
| `latest` | Most recently published stable release. |
| `vMAJOR.MINOR.PATCH` | An explicit stable version, for example `v0.2.1`. |
| `sha-<commit>` | Image built from a specific Git commit. |

Pull requests run checks without publishing. Pushes to `main` publish `edge`. To release a stable version, tag a tested commit and push the tag:

```sh
git tag v0.2.1
git push origin v0.2.1
```

The workflow builds and publishes the same image for Linux amd64 and arm64, updates both the version tag and `latest`, and creates a GitHub Release containing binaries for both architectures and SHA256 checksums. The Go build runs on the native runner and cross-compiles for each architecture.

## References

- [Arcane API](https://getarcane.app/docs/reference/api)
- [Arcane icon labels](https://getarcane.app/docs/reference/compose-labels)
- [cloudflared metrics endpoint source](https://github.com/cloudflare/cloudflared/blob/master/metrics/metrics.go)
- [Cloudflare tunnel configuration API](https://developers.cloudflare.com/api/tunnels/config/methods/get/)
- [Alpine.js CSP build](https://alpinejs.dev/advanced/csp)
