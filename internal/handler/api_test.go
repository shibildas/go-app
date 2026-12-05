package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/shibildas/go-weather/internal/weather"
)

type stubWeatherService struct {
	cities []weather.City
	report weather.Report
	err    error
}

func (s *stubWeatherService) SearchCities(_ context.Context, _ string, _ int) ([]weather.City, error) {
	return s.cities, s.err
}

func (s *stubWeatherService) GetWeather(_ context.Context, _ weather.City) (weather.Report, error) {
	return s.report, s.err
}

func (s *stubWeatherService) GetWeatherByCity(_ context.Context, _ string) (weather.Report, error) {
	return s.report, s.err
}

func (s *stubWeatherService) ReverseGeocode(_ context.Context, lat, lon float64) (weather.City, error) {
	return weather.City{Name: "Kochi", Country: "India", Latitude: lat, Longitude: lon}, s.err
}

func (s *stubWeatherService) LocateByIP(_ context.Context, _ string) (weather.City, error) {
	return weather.City{Name: "Kochi", Country: "India", Latitude: 9.9312, Longitude: 76.2673}, s.err
}

func TestHealthz(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewMux(&stubWeatherService{}, nil, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing security header")
	}
}

func TestWeatherEndpointInvalidCoords(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewMux(&stubWeatherService{}, nil, logger)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/weather?lat=999&lon=0", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestWeatherEndpointCityNotFound(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewMux(&stubWeatherService{err: weather.ErrCityNotFound}, nil, logger)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/weather?city=NoSuchPlace", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestWeatherEndpointSuccessAndStaticUI(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	staticFS := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><body>ok</body></html>")},
	}
	svc := &stubWeatherService{
		report: weather.Report{
			Location: weather.City{Name: "Tokyo", Country: "Japan"},
			Current:  weather.CurrentConditions{TemperatureC: 18.5, Condition: "Clear sky"},
		},
	}
	h := NewMux(svc, staticFS, logger)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/weather?city=Tokyo", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var got weather.Report
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Location.Name != "Tokyo" || got.Current.TemperatureC != 18.5 {
		t.Fatalf("unexpected report: %+v", got)
	}

	uiReq := httptest.NewRequest(http.MethodGet, "/", nil)
	uiRec := httptest.NewRecorder()
	h.ServeHTTP(uiRec, uiReq)
	if uiRec.Code != http.StatusOK {
		t.Fatalf("expected static index 200, got %d", uiRec.Code)
	}
}
