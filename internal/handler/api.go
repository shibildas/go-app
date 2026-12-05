package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shibildas/go-weather/internal/weather"
)

// WeatherService defines the weather operations required by HTTP handlers.
type WeatherService interface {
	SearchCities(ctx context.Context, query string, limit int) ([]weather.City, error)
	GetWeather(ctx context.Context, loc weather.City) (weather.Report, error)
	GetWeatherByCity(ctx context.Context, cityName string) (weather.Report, error)
	ReverseGeocode(ctx context.Context, lat, lon float64) (weather.City, error)
	LocateByIP(ctx context.Context, ip string) (weather.City, error)
}

// NewMux wires all API endpoints, health checks, and embedded web UI assets.
func NewMux(svc WeatherService, staticFS fs.FS, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /api/v1/cities", handleCities(svc, logger))
	mux.HandleFunc("GET /api/v1/weather", handleWeather(svc, logger))
	mux.HandleFunc("GET /api/v1/locate", handleLocate(svc, logger))

	if staticFS != nil {
		fileServer := http.FileServer(http.FS(staticFS))
		mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSONError(w, http.StatusNotFound, "endpoint not found")
				return
			}
			if strings.HasSuffix(r.URL.Path, ".css") || strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".svg") {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			fileServer.ServeHTTP(w, r)
		}))
	}

	return securityHeaders(mux)
}

func handleLocate(svc WeatherService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := extractClientIP(r)
		city, err := svc.LocateByIP(r.Context(), ip)
		if err != nil {
			logger.Warn("ip geolocation fallback failed", "error", err)
			writeJSONError(w, http.StatusNotFound, "unable to determine location")
			return
		}
		writeJSON(w, http.StatusOK, city)
	}
}

func extractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		candidate := strings.TrimSpace(parts[0])
		if isPublicIP(candidate) {
			return candidate
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); isPublicIP(xri) {
		return xri
	}
	return ""
}

func isPublicIP(ip string) bool {
	if ip == "" || ip == "127.0.0.1" || ip == "::1" || strings.HasPrefix(ip, "10.") || strings.HasPrefix(ip, "192.168.") {
		return false
	}
	return true
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "go-weather",
	})
}

func handleCities(svc WeatherService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(q) < 2 {
			writeJSON(w, http.StatusOK, map[string]any{"cities": []weather.City{}})
			return
		}
		cities, err := svc.SearchCities(r.Context(), q, 6)
		if err != nil {
			logger.Error("city search failed", "query", q, "error", err)
			writeJSONError(w, http.StatusBadGateway, "unable to search cities right now")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"cities": cities})
	}
}

func handleWeather(svc WeatherService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		cityName := strings.TrimSpace(q.Get("city"))
		latStr := strings.TrimSpace(q.Get("lat"))
		lonStr := strings.TrimSpace(q.Get("lon"))

		var (
			report weather.Report
			err    error
		)

		switch {
		case latStr != "" && lonStr != "":
			lat, latErr := strconv.ParseFloat(latStr, 64)
			lon, lonErr := strconv.ParseFloat(lonStr, 64)
			if latErr != nil || lonErr != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
				writeJSONError(w, http.StatusBadRequest, "invalid latitude or longitude")
				return
			}
			loc := weather.City{
				Name:      strings.TrimSpace(q.Get("name")),
				Region:    strings.TrimSpace(q.Get("region")),
				Country:   strings.TrimSpace(q.Get("country")),
				Latitude:  lat,
				Longitude: lon,
			}
			revCh := make(chan weather.City, 1)
			if loc.Name == "" {
				go func() {
					revCtx, cancel := context.WithTimeout(r.Context(), 2500*time.Millisecond)
					defer cancel()
					if resolved, revErr := svc.ReverseGeocode(revCtx, lat, lon); revErr == nil && resolved.Name != "" {
						revCh <- resolved
						return
					}
					revCh <- weather.City{}
				}()
			}
			report, err = svc.GetWeather(r.Context(), loc)
			if err == nil && loc.Name == "" {
				if resolved := <-revCh; resolved.Name != "" {
					report.Location.Name = resolved.Name
					report.Location.Region = resolved.Region
					report.Location.Country = resolved.Country
					report.Location.CountryCode = resolved.CountryCode
				}
			}
		case cityName != "":
			report, err = svc.GetWeatherByCity(r.Context(), cityName)
		default:
			// Default to Reykjavik when no query is provided
			report, err = svc.GetWeather(r.Context(), weather.City{
				Name:        "Reykjavik",
				Country:     "Iceland",
				CountryCode: "IS",
				Latitude:    64.1466,
				Longitude:   -21.9426,
			})
		}

		if err != nil {
			if errors.Is(err, weather.ErrCityNotFound) {
				writeJSONError(w, http.StatusNotFound, "city not found")
				return
			}
			logger.Error("weather fetch failed", "city", cityName, "lat", latStr, "lon", lonStr, "error", err)
			writeJSONError(w, http.StatusBadGateway, "unable to fetch weather data")
			return
		}

		writeJSON(w, http.StatusOK, report)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
