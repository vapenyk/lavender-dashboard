# Lavender Dashboard

A self-hosted dashboard that automatically discovers your Docker applications through Arcane. Open services over LAN, Tailscale or Cloudflare Tunnel, and monitor container and host resource usage.

One Docker container. Supports Linux **amd64** and **arm64**.

## Installation

You need Docker Compose and a running [Arcane](https://getarcane.app/) instance.

### 1. Create an Arcane API key

In Arcane, open **System → API Keys → Create API Key** and grant these read permissions:

- `environments:list`
- `containers:list`
- `containers:read`

Copy the key for the next step.

### 2. Configure the dashboard

Create a new project directory and download the Compose file and environment template.

```sh
mkdir -p ~/lavender-dashboard
cd ~/lavender-dashboard
curl -fsSL https://raw.githubusercontent.com/vapenyk/lavender-dashboard/main/compose.yaml -o compose.yaml
curl -fsSL https://raw.githubusercontent.com/vapenyk/lavender-dashboard/main/.env.example -o .env
chmod 600 .env
```

Edit `.env` with your own values.

```dotenv
ARCANE_URL=http://host.docker.internal:3552
ARCANE_API_KEY=your_arcane_api_key
DASHBOARD_NAME=My Server
LAN_HOST=my-server.local
TAILSCALE_HOST=my-server
DASHBOARD_PORT=8090
```

| Variable | What to set |
| --- | --- |
| `ARCANE_URL` | Arcane's address as seen from Docker. The default works when Arcane is on the same host and publishes port 3552. |
| `ARCANE_API_KEY` | The key created in step 1. |
| `DASHBOARD_NAME` | Display name. |
| `LAN_HOST` | Your server's local hostname or IP address. |
| `TAILSCALE_HOST` | Optional Tailscale IP or MagicDNS name. |
| `DASHBOARD_PORT` | HTTP port on the host. Use 80 to open the dashboard without specifying a port. |

If Arcane manages several environments, set `ARCANE_AGENT_ID` to select one. Otherwise, the local environment is discovered automatically.

### 3. Start the container

```sh
docker compose up -d
```

Open `http://YOUR_SERVER:8090`, or `http://YOUR_SERVER` if you selected port 80.

You can also create the project in Arcane using the same [compose.yaml](compose.yaml) and [.env.example](.env.example) files.

## Cloudflare Tunnel (optional)

To discover public application URLs, put Lavender Dashboard and cloudflared on the same Docker network.

Download the network override into your project directory:

```sh
curl -fsSL https://raw.githubusercontent.com/vapenyk/lavender-dashboard/main/compose.cloudflared.yaml -o compose.override.yaml
```

The override uses an existing Docker network named `tunnel`. If your cloudflared container uses a different network, set its name in `.env`:

```dotenv
CLOUDFLARED_NETWORK=tunnel
```

Apply the configuration:

```sh
docker compose up -d
```

The dashboard reads the connector's active configuration through its internal metrics endpoint and discovers public URLs automatically. Leave that endpoint on the private Docker network.

For a custom metrics port, set `CLOUDFLARED_URL=http://cloudflared:20241`. If the connector is on another host and its endpoint is unreachable, an optional Cloudflare API fallback is available in [.env.example](.env.example). It uses a scoped **Cloudflare Tunnel Read** token.

## How it works

- New Docker applications appear automatically, with their Arcane icons and published ports.
- Links use the network through which you opened the dashboard. Use the access selector to choose LAN, Tailscale or public links.
- The Resources tab displays CPU, RAM, network traffic, disk I/O, system information and container metric history.
- Host hardware is detected from Linux. Available temperature, frequency, battery and GPU metrics appear automatically.
- The Sensors tab groups hardware monitoring channels by device, with live values, thresholds and alarms. See [hardware sensors](backend/internal/sensors/README.md).
- The Power tab shows available input, battery, CPU package and rail measurements, with optional UPS monitoring. See [Power telemetry](backend/internal/power/README.md) for supported interfaces and measurement scope.
- Services without published web ports still appear with their status.

For applications that need explicit link or display overrides, add optional labels to the service in its Compose file:

```yaml
labels:
  lavender.name: "My App"
  lavender.port: "8080"
  lavender.scheme: "https"
  lavender.public-url: "https://app.example.com"
```

Use `lavender.hidden: "true"` to hide a service from the home screen. Arcane's own icon labels are supported, with [selfh.st icons](https://selfh.st/icons/) as a fallback.

The dashboard is intended for private LAN and tailnet access. Protect public access with an authentication layer. Keep API keys in the private `.env` file.

## UPS monitoring (optional)

Set `NUT_ADDRESS=host.docker.internal:3493` in `.env` to connect to a Network UPS Tools server. Set `NUT_UPS` to the device name if the server has several UPS devices. Apply changes with `docker compose up -d`.

## Updates

The default image is [ghcr.io/vapenyk/lavender-dashboard:latest](https://github.com/vapenyk/lavender-dashboard/pkgs/container/lavender-dashboard).

Update through Arcane or run:

```sh
docker compose pull
docker compose up -d
```

Choose another release channel by setting `DASHBOARD_IMAGE` in `.env`:

| Image tag | Channel |
| --- | --- |
| `latest` | Stable release (default) |
| `edge` | Latest manually triggered build from `main` |
| `v0.2.1` | A specific release |

For example:

```dotenv
DASHBOARD_IMAGE=ghcr.io/vapenyk/lavender-dashboard:edge
```

See all versions on the [releases page](https://github.com/vapenyk/lavender-dashboard/releases).

## Development

Go serves an embedded HTML, CSS and Alpine.js frontend. The production Docker image runs a single static Go binary.

### Project layout

```text
backend/
  main.go            Application entry point
  internal/
    dashboard/       Configuration, snapshot refresh and HTTP API
    arcane/          Arcane client, container discovery and resource history
    cloudflare/      Cloudflare Tunnel discovery
    apps/            Application and resource views, icon cache
    host/            Host identification, CPU, memory and storage metrics
    power/           Power telemetry providers
    gpu/             Graphics discovery and telemetry
    sensors/         Hardware sensors and thermal zones
    sysfs/           Linux sysfs readers
    httpclient/      Shared HTTP transport and JSON requests
frontend/            HTML, CSS, Alpine.js and embedded assets
go.mod               Shared Go module
```

The dashboard package coordinates the data providers. Hardware collectors depend on sysfs readers, and the application view combines Arcane containers with Cloudflare routes. Tests live next to the packages they cover.

Run `go test ./...` and `go vet ./...` to check the code, or `go run ./backend` to start the server locally. The frontend is embedded by Go, so it needs no separate build step. Build the Docker image locally with:

```sh
docker compose -f compose.yaml -f compose.build.yaml up -d --build
```

Ordinary commits and pushes to `main` do not trigger CI. Pull requests run checks.

To publish `edge`, go to **Actions → CI and release → Run workflow** and choose `main`. From the CLI:

```sh
gh workflow run ci-release.yml --ref main
```

Push a version tag to publish a stable image and GitHub Release:

```sh
git tag v0.3.0
git push origin v0.3.0
```

The [GitHub Actions workflow](.github/workflows/ci-release.yml) builds both architectures and attaches binaries and checksums to the release.

MIT license.
