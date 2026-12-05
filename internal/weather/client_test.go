package weather

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestSearchCities(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("name") != "Tokyo" {
				t.Fatalf("expected query name=Tokyo, got %q", r.URL.Query().Get("name"))
			}
			return jsonResponse(http.StatusOK, `{
				"results": [{
					"name": "Tokyo",
					"admin1": "Tokyo",
					"country": "Japan",
					"country_code": "JP",
					"latitude": 35.6895,
					"longitude": 139.6917,
					"timezone": "Asia/Tokyo"
				}]
			}`), nil
		}),
	}

	client := NewClient(WithHTTPClient(hc))
	cities, err := client.SearchCities(context.Background(), "Tokyo", 5)
	if err != nil {
		t.Fatalf("SearchCities failed: %v", err)
	}
	if len(cities) != 1 || cities[0].Name != "Tokyo" || cities[0].CountryCode != "JP" {
		t.Fatalf("unexpected cities: %+v", cities)
	}
}

func TestGetWeatherAndCaching(t *testing.T) {
	var hits atomic.Int32
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hits.Add(1)
			return jsonResponse(http.StatusOK, `{
				"timezone": "Europe/London",
				"current": {
					"time": "2026-12-05T14:00",
					"temperature_2m": 12.4,
					"relative_humidity_2m": 71,
					"apparent_temperature": 10.9,
					"is_day": 1,
					"precipitation": 0.0,
					"weather_code": 2,
					"cloud_cover": 40,
					"pressure_msl": 1018.2,
					"wind_speed_10m": 14.5,
					"wind_direction_10m": 225
				},
				"hourly": {
					"time": ["2026-12-05T14:00", "2026-12-05T15:00"],
					"temperature_2m": [12.4, 12.0],
					"precipitation_probability": [10, 20],
					"weather_code": [2, 3],
					"is_day": [1, 1],
					"wind_speed_10m": [14.5, 13.0],
					"uv_index": [1.5, 1.0]
				},
				"daily": {
					"time": ["2026-12-05"],
					"weather_code": [2],
					"temperature_2m_max": [13.5],
					"temperature_2m_min": [7.2],
					"sunrise": ["2026-12-05T07:49"],
					"sunset": ["2026-12-05T15:52"],
					"uv_index_max": [1.8],
					"precipitation_probability_max": [25],
					"wind_speed_10m_max": [18.0]
				}
			}`), nil
		}),
	}

	client := NewClient(WithHTTPClient(hc), WithCacheTTL(time.Minute))
	loc := City{Name: "London", Country: "United Kingdom", Latitude: 51.5072, Longitude: -0.1276}

	first, err := client.GetWeather(context.Background(), loc)
	if err != nil {
		t.Fatalf("GetWeather first call failed: %v", err)
	}
	if first.Cached {
		t.Fatalf("expected first call Cached=false")
	}
	if first.Current.Condition != "Partly cloudy" || first.Current.TemperatureC != 12.4 {
		t.Fatalf("unexpected current weather: %+v", first.Current)
	}
	if len(first.Hourly) != 2 || len(first.Daily) != 1 {
		t.Fatalf("unexpected series lengths: hourly=%d daily=%d", len(first.Hourly), len(first.Daily))
	}

	second, err := client.GetWeather(context.Background(), loc)
	if err != nil {
		t.Fatalf("GetWeather second call failed: %v", err)
	}
	if !second.Cached {
		t.Fatalf("expected second call Cached=true")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", hits.Load())
	}
}

func TestSplitDailyHistory(t *testing.T) {
	all := []DailyPoint{
		{Date: "2026-12-03", TempMaxC: 11},
		{Date: "2026-12-04", TempMaxC: 12},
		{Date: "2026-12-05", TempMaxC: 14},
		{Date: "2026-12-06", TempMaxC: 15},
	}
	hist, forecast := splitDailyHistory(all, "2026-12-05T14:00")
	if len(hist) != 2 || hist[0].Date != "2026-12-03" || hist[1].Date != "2026-12-04" {
		t.Fatalf("unexpected history: %+v", hist)
	}
	if len(forecast) != 2 || forecast[0].Date != "2026-12-05" || forecast[1].Date != "2026-12-06" {
		t.Fatalf("unexpected forecast: %+v", forecast)
	}
}

func TestGetWeatherByCityNotFound(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, `{"results": []}`), nil
		}),
	}

	client := NewClient(WithHTTPClient(hc))
	_, err := client.GetWeatherByCity(context.Background(), "AtlantisNowhere")
	if !errors.Is(err, ErrCityNotFound) {
		t.Fatalf("expected ErrCityNotFound, got %v", err)
	}
}
