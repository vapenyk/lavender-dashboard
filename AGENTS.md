# Lavender Dashboard

## Run and verify

- Run from the repository root: `go test ./...` then `go vet ./...`. Tests use fake Docker/Cloudflare HTTP servers, temporary sysfs trees and SQLite files; no running Compose stack is needed.
- For template or asset changes, run `go test ./backend/internal/dashboard -run TestDashboardServesShellAndPublicAssets`. For a changed browser module, use `node --input-type=module --check < frontend/static/dashboard.js` (substitute the changed file). CI checks every `.js` under `frontend/static` this way; there is no frontend build step or npm setup.
- For a local smoke test, run `HISTORY_PATH="$(mktemp -d)/history.db" go run ./backend` to keep SQLite out of the checkout. The binary reads process environment, not `.env`, and always listens on `:8090`. `DASHBOARD_PORT` only changes the Compose host mapping. Live container data requires Docker socket access or a reachable `DOCKER_HOST`.
- To run the current checkout in Compose, use `docker compose -f compose.yaml -f compose.build.yaml up -d --build`. Plain `docker compose up -d` defaults to the published `edge` image.

## Where changes belong

- `backend/main.go` passes `frontend/embed.go`'s embedded assets to `backend/internal/dashboard`. That package renders `frontend/templates/index.html` at startup and serves `frontend/static` at the URL root. Restart `go run` after editing either directory. Keep scripts same-origin and external to templates to satisfy the server's CSP. The portable UI kit can be previewed at `/ui/example.html`; keep it independent of dashboard APIs and views.
- `backend/internal/dashboard/state.go` assembles the snapshot consumed by `frontend/static/live.js`. `/api/events?delta=1` sends a full snapshot on connect, then changed top-level fields; the browser shallow-merges those updates.
- When changing Docker API calls, check the socket proxy allowlist in `compose.yaml`. Container inspection can expose environment variables; keep raw inspect data out of browser responses.

## CI and releases

- `.github/workflows/ci-release.yml` checks PRs targeting `main`; ordinary pushes to `main` do not trigger it. Manual dispatch on `main` publishes `edge`; pushing a `vMAJOR.MINOR.PATCH` tag publishes the stable image and GitHub Release.
