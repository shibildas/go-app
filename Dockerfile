# syntax=docker/dockerfile:1.7
# Production Dockerfile for Meridian Go Weather App (Render.com & container ready)
# - Multi-stage build: Go compiler & source stay in builder stage
# - Static stripped binary (CGO_ENABLED=0, -trimpath, -ldflags="-s -w")
# - FROM scratch + ca-certificates.crt for live HTTPS Open-Meteo requests
# - Non-root USER 65532:65532 (distroless/scratch nonroot convention)
# - Exec-form ENTRYPOINT so PID 1 receives SIGTERM directly (~1s graceful drain)
FROM golang:1.23 AS builder

WORKDIR /src

COPY go.mod go.sum* ./
RUN --mount=type=secret,id=build_token,required=false \
    go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/weather-server ./cmd/server

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/weather-server /weather-server

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/weather-server"]
