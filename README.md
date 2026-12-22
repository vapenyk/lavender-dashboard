# Lavender Dashboard

A self-hosted dashboard that automatically discovers your Docker applications directly through the Docker Engine API. Open services over LAN, Tailscale or Cloudflare Tunnel, and monitor container and host resource usage.

One Compose project containing the dashboard and a restricted Docker socket proxy. Supports Linux **amd64** and **arm64**.

## Installation

You need Docker Engine and Docker Compose.

```sh
mkdir -p ~/lavender-dashboard
cd ~/lavender-dashboard
curl -fsSL https://raw.githubusercontent.com/vapenyk/lavender-dashboard/main/compose.yaml -o compose.yaml
docker compose up -d
```

Open `http://YOUR_SERVER:8090`. Docker applications and live resource metrics are discovered automatically.

### Optional configuration

Download and edit the environment template if you want to customize access or other settings.

```sh
curl -fsSL https://raw.githubusercontent.com/vapenyk/lavender-dashboard/main/.env.example -o .env
chmod 600 .env
```

| Variable | What to set |
| --- | --- |
| `DASHBOARD_NAME` | Display name. Defaults to Lavender. |
| `LAN_HOST` | Optional local hostname or IP for the LAN access selector. |
| `TAILSCALE_HOST` | Optional Tailscale IP or MagicDNS name. |
| `DASHBOARD_PORT` | HTTP port on the host. Use 80 to open the dashboard without specifying a port. |
| `DASHBOARD_IMAGE` | Image tag. The Docker API preview uses `edge`. |
| `HISTORY_PATH` | Database path inside the writable history volume. Defaults to `/data/history.db`. |

Apply changes with `docker compose up -d`.

The [socket proxy](https://github.com/wollomatic/socket-proxy) is isolated on an internal Docker network. It permits only Docker API version discovery, container listing, inspection and statistics. The proxy has no published host port. Inspection data includes container configuration, so Lavender extracts only the network metadata needed for discovery and never sends environment variables to the browser.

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

- New Docker applications appear automatically with icons and published ports. Names and icons use optional container labels, OCI image titles and the [selfh.st icon catalog](https://selfh.st/icons/).
- Links use the network through which you opened the dashboard. Use the access selector to choose LAN, Tailscale or public links.
- The Resources page has Containers and Hardware views, with CPU, memory, network and disk history available on demand.
- Host hardware is detected from Linux. Available temperature, frequency, battery and GPU metrics appear automatically.
- The Sensors tab groups hardware monitoring channels by device, with live values, thresholds and alarms. See [hardware sensors](backend/internal/sensors/README.md).
- The Power tab shows available input, battery, CPU package and rail measurements, with optional UPS monitoring. See [Power telemetry](backend/internal/power/README.md) for supported interfaces and measurement scope.
- Services without published web ports still appear with their status.
- Running container managers (`arcane`, `portainer`, `dockge`, `komodo`) are detected automatically and surfaced in a `Manage` button next to the search bar. When several managers are running, a dropdown remembers your last selection.

For applications that need explicit link or display overrides, add optional labels to the service in its Compose file:

```yaml
labels:
  lavender.name: "My App"
  lavender.port: "8080"
  lavender.icon: "my-app"
  lavender.scheme: "https"
  lavender.public-url: "https://app.example.com"
  lavender.manager: "true"
  lavender.manager-path: "/projects"
```

Use `lavender.hidden: "true"` to hide a service from the home screen (detected container managers still stay available in the `Manage` button). Set `lavender.manager: "true"` to expose a custom manager, `lavender.manager: "false"` to opt out of auto-detection, and `lavender.manager-path` to override its landing path. Existing Arcane icon and visibility labels remain compatible. The catalog is refreshed automatically. Colored SVGs retain their original colors, while monochrome SVGs use the available contrast variant for the selected theme. Use `lavender.icon-light` and `lavender.icon-dark` for specific theme overrides.

For services using host networking, Docker does not identify published host ports. Set `lavender.port` when a host-network container has a web interface.

The dashboard is intended for private LAN and tailnet access. Protect public access with an authentication layer. Keep API keys in the private `.env` file.

## Resource history

Resource statistics are collected directly from Docker and sampled every five seconds. The latest hour uses a bounded in-memory buffer. One-minute averages are persisted to a SQLite database in the named `history` volume in batches every five minutes and retained for seven days. A graceful shutdown flushes the pending averages; an unexpected shutdown can lose roughly the last five to six minutes of unflushed samples. The one-hour view combines available minute averages with recent five-second samples.

Compose replicas use their project, service and replica number as a stable history identity when those labels uniquely identify a container. Standalone containers and ambiguous replicas use their container IDs. Existing instance-ID records remain readable for the current container, and new Compose history follows recreated containers. History belonging to containers replaced before stable identities were recorded cannot be automatically attributed to a service. Keep the named volume to preserve the database across image updates.

## UPS monitoring (optional)

Set `NUT_ADDRESS=host.docker.internal:3493` in `.env` to connect to a Network UPS Tools server. Set `NUT_UPS` to the device name if the server has several UPS devices. Apply changes with `docker compose up -d`.

## Updates

The Docker API preview uses [ghcr.io/vapenyk/lavender-dashboard:edge](https://github.com/vapenyk/lavender-dashboard/pkgs/container/lavender-dashboard).

Update the Compose project with:

```sh
docker compose pull
docker compose up -d
```

Choose another release channel by setting `DASHBOARD_IMAGE` in `.env`:

| Image tag | Channel |
| --- | --- |
| `edge` | Latest manually triggered Docker API preview build (default) |
| `latest` | Stable release |
| Version tag | A specific release |

For example:

```dotenv
DASHBOARD_IMAGE=ghcr.io/vapenyk/lavender-dashboard:edge
```

For the older Arcane-based v0.3.0 release, use the matching [Compose file](https://github.com/vapenyk/lavender-dashboard/blob/v0.3.0/compose.yaml). Existing installations can migrate by replacing their Compose files with the current versions, retaining their optional environment settings and removing the obsolete Arcane connection variables. Resource history starts recording after migration.

See all versions on the [releases page](https://github.com/vapenyk/lavender-dashboard/releases).

## Development

Go serves an embedded HTML, Basecoat CSS and Alpine.js frontend. The production Docker image runs a single static Go binary.

The dashboard has a compact application launcher, expandable host metrics, detailed Resources, Power and Sensors pages, and responsive desktop and mobile navigation. The launcher shows applications with discoverable links by default. All services reveals internal containers, grouped by Compose project when several services share a project. Container history expands within the container list. Tap an app to open it. The details button, right-click or touch-and-hold open its resource metrics and available LAN, Tailscale and public links. Swipe horizontally on the mobile dock to switch pages. The theme follows the device by default; the button next to the connection status cycles through system, light and dark. Theme and connection preferences are stored in the browser.

The precompiled [Basecoat CSS](https://basecoatui.com/) 1.4.9 Luma stylesheet and its interactive components, Alpine.js and Chart.js are included in separate directories under `frontend/vendor/`, together with their licenses. The interface uses the local system font. Chart libraries load only when opening container history. Static text assets are compressed once in memory and revalidated by content, and background tabs pause live events. The interface uses local assets and requires no frontend build or runtime CDN dependency.

Basecoat provides component appearances and interactions, and Tailwind utilities handle layout. The sensor cards are plain `details` elements styled with Tailwind. `frontend/styles/dashboard.css` defines semantic metric colors, layout and animation timing. The small Tailwind utility stylesheet is also checked in, so only contributors who change utility classes in `index.html` or `partials/` need to regenerate it. The standalone Basecoat bundle does not include general Tailwind utilities.

To regenerate the utility stylesheet, use the pinned Tailwind CLI in a temporary directory:

```sh
tmp="$(mktemp -d)"
npm install --prefix "$tmp" --no-audit --no-fund tailwindcss@4.3.5 @tailwindcss/cli@4.3.5
cp -r frontend/index.html frontend/partials frontend/utilities.input.css "$tmp/"
"$tmp/node_modules/.bin/tailwindcss" -i "$tmp/utilities.input.css" -o frontend/vendor/tailwind/utilities.css --minify
```

Docker builds and GitHub Actions use the checked-in stylesheet directly.

### Project layout

```text
backend/
  main.go            Application entry point
  internal/
    dashboard/       Configuration, snapshot refresh and HTTP API
    docker/          Docker Engine client, container discovery and live statistics
    history/         Short-term buffer and persistent SQLite minute averages
    cloudflare/      Cloudflare Tunnel discovery
    apps/            Application and resource views, icon cache
    host/            Host identification, CPU, memory and storage metrics
    power/           Power telemetry providers
    gpu/             Graphics discovery and telemetry
    sensors/         Hardware sensors and thermal zones
    sysfs/           Linux sysfs readers
    httpclient/      Shared HTTP transport and JSON requests
frontend/
  index.html         Page skeleton
  partials/          Sections and shared blocks as Go templates
  js/                Data preparation, formatting, charts and early theme
    dashboard.js     Shared state; merges the parts in dashboard/
    dashboard/       Connection, apps, resources, hardware, overview and UI
  styles/            Theme tokens and dashboard-specific CSS
  assets/            Icon sprite
  vendor/            Basecoat, Tailwind utilities, Alpine.js and Chart.js
go.mod               Shared Go module
```

The dashboard package coordinates the data providers. Hardware collectors depend on sysfs readers, and the application view combines Docker containers with Cloudflare routes. Tests live next to the packages they cover.

Run `go test ./...` and `go vet ./...` to check the code, or `go run ./backend` to start the server locally. The frontend is embedded by Go, which assembles `index.html` from the partials at startup, so it needs no separate build step. Build the Docker image locally with:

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
git tag v0.5.0
git push origin v0.5.0
```

The [GitHub Actions workflow](.github/workflows/ci-release.yml) builds both architectures and attaches binaries and checksums to the release.

MIT license.
