#!/usr/bin/env bash
set -euo pipefail

echo "=== Go Weather App Docker Optimization Benchmark ==="

echo "[1/5] Building Step 0 (Naive ~1.1 GB baseline, no .dockerignore)..."
# Temporarily build with an empty ignore file to demonstrate naive context leak
cp .dockerignore .dockerignore.bak
printf "" > .dockerignore
printf "LOCAL_TEST_PASSWORD=super_secret_dev_only\n" > .env
trap 'mv -f .dockerignore.bak .dockerignore 2>/dev/null || true; rm -f .env' EXIT

docker build -f docker/Dockerfile.step0-naive -t go-weather:step0-naive .

echo "[2/5] Restoring .dockerignore and building Step 1-3..."
mv -f .dockerignore.bak .dockerignore
docker build -f docker/Dockerfile.step2-cache -t go-weather:step2-cache .
docker build -f docker/Dockerfile.step3-apt -t go-weather:step3-apt .

echo "[3/5] Building Step 4-6 & Final Production Image (<8 MB scratch)..."
docker build -f docker/Dockerfile.step4-scratch -t go-weather:step4-scratch .
docker build -f Dockerfile -t go-weather:prod .

echo ""
echo "=== Image Size Comparison ==="
docker images --format "table {{.Repository}}:{{.Tag}}\t{{.Size}}" | grep -E "REPOSITORY|go-weather:"

echo ""
echo "=== Secret Leak Verification ==="
echo -n "Step 0 (naive) contains .env? "
docker run --rm --entrypoint /bin/sh go-weather:step0-naive -c "test -f /app/.env && echo YES || echo NO"
echo -n "Step 2 (.dockerignore) contains .env? "
docker run --rm --entrypoint /bin/sh go-weather:step2-cache -c "test -f /app/.env && echo YES || echo NO"

echo ""
echo "=== SIGTERM Graceful Shutdown Timing ==="
docker rm -f weather-naive-test weather-prod-test >/dev/null 2>&1 || true

docker run -d --name weather-naive-test go-weather:step0-naive >/dev/null
sleep 1
t0=$(date +%s)
docker stop weather-naive-test >/dev/null
t1=$(date +%s)
echo "Step 0 (shell-form CMD) stop time: $((t1 - t0))s"
docker rm weather-naive-test >/dev/null

docker run -d --name weather-prod-test -e PORT=10000 -p 10000:10000 go-weather:prod >/dev/null
sleep 1
echo "Render dry-run /healthz:"
curl -sS http://localhost:10000/healthz && echo ""
echo "Render dry-run live Open-Meteo HTTPS call (/api/v1/weather?city=Tokyo):"
curl -sS "http://localhost:10000/api/v1/weather?city=Tokyo" | head -c 260 && echo "..."
t2=$(date +%s)
docker stop weather-prod-test >/dev/null
t3=$(date +%s)
echo "Prod (exec-form ENTRYPOINT + USER 65532) stop time: $((t3 - t2))s"
docker rm weather-prod-test >/dev/null
