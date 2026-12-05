# Meridian — Go Weather App (<8 MB Scratch Docker Image + Render Ready)

A single-binary Go 1.23 weather web application powered by live [Open-Meteo](https://open-meteo.com/) HTTPS APIs, crafted with an atmospheric editorial UI embedded directly via `//go:embed`, and packaged into a hardened **<8 MB** `FROM scratch` Docker container.

## Highlights
- **Single Static Binary (~6 MB)**: Pure Go stdlib backend + embedded frontend (`web/`) compiled with `CGO_ENABLED=0 -trimpath -ldflags="-s -w"`.
- **Live Weather API**: Real-time conditions, 24-hour temperature & precipitation curve, atmospheric telemetry, 7-day outlook, and city autocomplete via Open-Meteo (no API key required).
- **7-Step Docker Optimization Lab (`docker/`)**: Reproducible progression from a naive ~1.1 GB image down to a `<8 MB` hardened `FROM scratch` image with `.dockerignore`, layer cache ordering, single-line `apt` cleanup, multi-stage builds, BuildKit secret mounts, non-root `USER 65532:65532`, and exec-form `ENTRYPOINT` for 1-second `SIGTERM` graceful shutdown.
- **Render.com Ready**: Ships with `render.yaml` Blueprint, dynamic `$PORT` binding on `0.0.0.0`, `/healthz` readiness endpoint, and zero-downtime `SIGTERM` connection draining.

## Quick Start (Local)
```bash
go test -race -v ./...
go run ./cmd/server
# Open http://localhost:8080
```

## Run the Docker Optimization Benchmark Lab
Start Docker Desktop, then run:
```bash
./scripts/benchmark_docker.sh
```
This builds the progression (`step0-naive` → `step2-cache` → `step3-apt` → `step4-scratch` → `prod`), compares image sizes, verifies `.env` is excluded from layers, tests Render's `PORT=10000` dry-run with live Open-Meteo HTTPS calls, and compares shell-form `SIGKILL` (~11s) vs. exec-form `SIGTERM` (~1s) shutdown times.

## Deploy to Render.com
1. Push this repository to GitHub.
2. In the [Render Dashboard](https://dashboard.render.com/), click **New + → Blueprint**.
3. Connect your GitHub repository — Render automatically detects `render.yaml` and builds `./Dockerfile`.
4. Render injects `PORT`, verifies `GET /healthz`, and serves your `<8 MB` container over HTTPS.

## API Endpoints
- `GET /healthz` — Container & Render health check
- `GET /api/v1/cities?q=Tokyo` — City geocoding autocomplete
- `GET /api/v1/weather?city=Tokyo` or `?lat=35.6895&lon=139.6917` — Current, 24h hourly, and 7-day forecast JSON
