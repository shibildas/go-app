package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultForecastURL  = "https://api.open-meteo.com/v1/forecast"
	defaultArchiveURL   = "https://archive-api.open-meteo.com/v1/archive"
	defaultFallbackURL  = "https://api.met.no/weatherapi/locationforecast/2.0/compact"
	defaultGeocodingURL = "https://geocoding-api.open-meteo.com/v1/search"
	defaultReverseURL   = "https://api.bigdatacloud.net/data/reverse-geocode-client"
	defaultNominatimURL = "https://nominatim.openstreetmap.org/reverse"
	defaultIPLocateURL  = "https://ipwho.is"
	defaultUserAgent    = "meridian-weather/1.0 (https://github.com/shibildas/go-app)"
)

var (
	ErrCityNotFound = errors.New("city not found")
	ErrUpstream     = errors.New("weather upstream error")
)

// Client fetches weather and geocoding data from Open-Meteo with an in-memory TTL cache.
type Client struct {
	httpClient   *http.Client
	forecastURL  string
	fallbackURL  string
	geocodingURL string
	reverseURL   string
	ipLocateURL  string
	cacheTTL     time.Duration

	mu    sync.RWMutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	report    Report
	expiresAt time.Time
}

// Option customizes a Client.
type Option func(*Client)

// WithBaseURLs overrides the Open-Meteo endpoints (primarily for testing).
func WithBaseURLs(forecastURL, geocodingURL string) Option {
	return func(c *Client) {
		if forecastURL != "" {
			c.forecastURL = forecastURL
		}
		if geocodingURL != "" {
			c.geocodingURL = geocodingURL
		}
	}
}

// WithCacheTTL sets the in-memory report cache duration.
func WithCacheTTL(ttl time.Duration) Option {
	return func(c *Client) {
		if ttl > 0 {
			c.cacheTTL = ttl
		}
	}
}

// WithHTTPClient supplies a custom http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// NewClient constructs a configured Open-Meteo Client.
func NewClient(opts ...Option) *Client {
	dialer := &net.Dialer{
		Timeout:   6 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if conn, err := dialer.DialContext(ctx, "tcp4", addr); err == nil {
				return conn, nil
			}
			return dialer.DialContext(ctx, network, addr)
		},
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	c := &Client{
		httpClient: &http.Client{
			Timeout:   20 * time.Second,
			Transport: transport,
		},
		forecastURL:  defaultForecastURL,
		fallbackURL:  defaultFallbackURL,
		geocodingURL: defaultGeocodingURL,
		reverseURL:   defaultReverseURL,
		ipLocateURL:  defaultIPLocateURL,
		cacheTTL:     5 * time.Minute,
		cache:        make(map[string]cacheEntry),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type reverseGeocodeResponse struct {
	City                 string `json:"city"`
	Locality             string `json:"locality"`
	PrincipalSubdivision string `json:"principalSubdivision"`
	CountryName          string `json:"countryName"`
	CountryCode          string `json:"countryCode"`
}

// ReverseGeocode resolves latitude/longitude into a human-readable City.
func (c *Client) ReverseGeocode(ctx context.Context, lat, lon float64) (City, error) {
	if city, err := c.reverseBigDataCloud(ctx, lat, lon); err == nil && city.Name != "" {
		return city, nil
	}
	return c.reverseNominatim(ctx, lat, lon)
}

func (c *Client) reverseBigDataCloud(ctx context.Context, lat, lon float64) (City, error) {
	u, err := url.Parse(c.reverseURL)
	if err != nil {
		return City{}, err
	}
	params := u.Query()
	params.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	params.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	params.Set("localityLanguage", "en")
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return City{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return City{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return City{}, fmt.Errorf("%w: reverse geocode status %d", ErrUpstream, resp.StatusCode)
	}

	var raw reverseGeocodeResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return City{}, err
	}
	name := strings.TrimSpace(raw.City)
	if name == "" {
		name = strings.TrimSpace(raw.Locality)
	}
	if name == "" {
		name = strings.TrimSpace(raw.PrincipalSubdivision)
	}
	return City{
		Name:        name,
		Region:      strings.TrimSpace(raw.PrincipalSubdivision),
		Country:     strings.TrimSpace(raw.CountryName),
		CountryCode: strings.TrimSpace(raw.CountryCode),
		Latitude:    lat,
		Longitude:   lon,
	}, nil
}

type nominatimResponse struct {
	Address struct {
		City        string `json:"city"`
		Town        string `json:"town"`
		Village     string `json:"village"`
		Suburb      string `json:"suburb"`
		State       string `json:"state"`
		Country     string `json:"country"`
		CountryCode string `json:"country_code"`
	} `json:"address"`
}

func (c *Client) reverseNominatim(ctx context.Context, lat, lon float64) (City, error) {
	u, err := url.Parse(defaultNominatimURL)
	if err != nil {
		return City{}, err
	}
	params := u.Query()
	params.Set("format", "jsonv2")
	params.Set("lat", strconv.FormatFloat(lat, 'f', 4, 64))
	params.Set("lon", strconv.FormatFloat(lon, 'f', 4, 64))
	params.Set("zoom", "10")
	params.Set("accept-language", "en")
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return City{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return City{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return City{}, fmt.Errorf("%w: nominatim status %d", ErrUpstream, resp.StatusCode)
	}

	var raw nominatimResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return City{}, err
	}
	name := firstNonEmpty(raw.Address.City, raw.Address.Town, raw.Address.Village, raw.Address.Suburb, raw.Address.State)
	return City{
		Name:        name,
		Region:      strings.TrimSpace(raw.Address.State),
		Country:     strings.TrimSpace(raw.Address.Country),
		CountryCode: strings.ToUpper(strings.TrimSpace(raw.Address.CountryCode)),
		Latitude:    lat,
		Longitude:   lon,
	}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

type ipLocateResponse struct {
	Success     bool    `json:"success"`
	City        string  `json:"city"`
	Region      string  `json:"region"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

// LocateByIP resolves an approximate City from a client IP address (empty string uses caller's public IP).
func (c *Client) LocateByIP(ctx context.Context, ip string) (City, error) {
	endpoint := strings.TrimRight(c.ipLocateURL, "/")
	if cleanIP := strings.TrimSpace(ip); cleanIP != "" {
		endpoint += "/" + url.PathEscape(cleanIP)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return City{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "go-weather-app/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return City{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return City{}, fmt.Errorf("%w: ip locate status %d", ErrUpstream, resp.StatusCode)
	}

	var raw ipLocateResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return City{}, fmt.Errorf("%w: decode ip locate: %v", ErrUpstream, err)
	}
	if !raw.Success || (raw.Latitude == 0 && raw.Longitude == 0) {
		return City{}, ErrCityNotFound
	}
	return City{
		Name:        strings.TrimSpace(raw.City),
		Region:      strings.TrimSpace(raw.Region),
		Country:     strings.TrimSpace(raw.Country),
		CountryCode: strings.TrimSpace(raw.CountryCode),
		Latitude:    raw.Latitude,
		Longitude:   raw.Longitude,
	}, nil
}

type geocodeResponse struct {
	Results []struct {
		Name        string  `json:"name"`
		Admin1      string  `json:"admin1"`
		Country     string  `json:"country"`
		CountryCode string  `json:"country_code"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		Timezone    string  `json:"timezone"`
	} `json:"results"`
}

// SearchCities queries Open-Meteo geocoding for matching places.
func (c *Client) SearchCities(ctx context.Context, query string, limit int) ([]City, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return []City{}, nil
	}
	if limit <= 0 || limit > 10 {
		limit = 6
	}

	u, err := url.Parse(c.geocodingURL)
	if err != nil {
		return nil, fmt.Errorf("invalid geocoding url: %w", err)
	}
	params := u.Query()
	params.Set("name", q)
	params.Set("count", strconv.Itoa(limit))
	params.Set("language", "en")
	params.Set("format", "json")
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "go-weather-app/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: geocoding status %d", ErrUpstream, resp.StatusCode)
	}

	var raw geocodeResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: decode geocoding: %v", ErrUpstream, err)
	}

	cities := make([]City, 0, len(raw.Results))
	for _, r := range raw.Results {
		cities = append(cities, City{
			Name:        r.Name,
			Region:      r.Admin1,
			Country:     r.Country,
			CountryCode: r.CountryCode,
			Latitude:    r.Latitude,
			Longitude:   r.Longitude,
			Timezone:    r.Timezone,
		})
	}
	return cities, nil
}

type forecastResponse struct {
	Timezone string `json:"timezone"`
	Current  struct {
		Time          string  `json:"time"`
		Temperature   float64 `json:"temperature_2m"`
		Humidity      int     `json:"relative_humidity_2m"`
		ApparentTemp  float64 `json:"apparent_temperature"`
		IsDay         int     `json:"is_day"`
		Precipitation float64 `json:"precipitation"`
		WeatherCode   int     `json:"weather_code"`
		CloudCover    int     `json:"cloud_cover"`
		Pressure      float64 `json:"pressure_msl"`
		WindSpeed     float64 `json:"wind_speed_10m"`
		WindDirection int     `json:"wind_direction_10m"`
	} `json:"current"`
	Hourly struct {
		Time        []string   `json:"time"`
		Temperature []*float64 `json:"temperature_2m"`
		PrecipProb  []*int     `json:"precipitation_probability"`
		WeatherCode []*int     `json:"weather_code"`
		IsDay       []*int     `json:"is_day"`
		WindSpeed   []*float64 `json:"wind_speed_10m"`
		UVIndex     []*float64 `json:"uv_index"`
	} `json:"hourly"`
	Daily struct {
		Time         []string   `json:"time"`
		WeatherCode  []*int     `json:"weather_code"`
		TempMax      []*float64 `json:"temperature_2m_max"`
		TempMin      []*float64 `json:"temperature_2m_min"`
		Sunrise      []string   `json:"sunrise"`
		Sunset       []string   `json:"sunset"`
		UVIndexMax   []*float64 `json:"uv_index_max"`
		PrecipMax    []*int     `json:"precipitation_probability_max"`
		WindSpeedMax []*float64 `json:"wind_speed_10m_max"`
	} `json:"daily"`
}

// GetWeatherByCity resolves a city name and fetches its weather report.
func (c *Client) GetWeatherByCity(ctx context.Context, cityName string) (Report, error) {
	cities, err := c.SearchCities(ctx, cityName, 1)
	if err != nil {
		return Report{}, err
	}
	if len(cities) == 0 {
		return Report{}, fmt.Errorf("%w: %q", ErrCityNotFound, cityName)
	}
	return c.GetWeather(ctx, cities[0])
}

// GetWeather fetches current, 24h hourly, and 7-day daily weather for a location.
func (c *Client) GetWeather(ctx context.Context, loc City) (Report, error) {
	key := cacheKey(loc.Latitude, loc.Longitude)

	c.mu.RLock()
	entry, ok := c.cache[key]
	c.mu.RUnlock()
	if ok && time.Now().Before(entry.expiresAt) {
		cached := entry.report
		if loc.Name != "" {
			cached.Location.Name = loc.Name
		}
		if loc.Country != "" {
			cached.Location.Country = loc.Country
		}
		if loc.Region != "" {
			cached.Location.Region = loc.Region
		}
		cached.Cached = true
		return cached, nil
	}

	report, err := c.fetchOpenMeteo(ctx, loc)
	if err != nil {
		fallbackReport, fbErr := c.fetchMetNorway(ctx, loc)
		if fbErr != nil {
			return Report{}, fmt.Errorf("%w: open-meteo (%v); met.no (%v)", ErrUpstream, err, fbErr)
		}
		report = fallbackReport
	}

	c.mu.Lock()
	c.cache[key] = cacheEntry{
		report:    report,
		expiresAt: time.Now().Add(c.cacheTTL),
	}
	c.mu.Unlock()

	return report, nil
}

func (c *Client) fetchOpenMeteo(ctx context.Context, loc City) (Report, error) {
	u, err := url.Parse(c.forecastURL)
	if err != nil {
		return Report{}, fmt.Errorf("invalid forecast url: %w", err)
	}
	params := u.Query()
	params.Set("latitude", strconv.FormatFloat(loc.Latitude, 'f', 4, 64))
	params.Set("longitude", strconv.FormatFloat(loc.Longitude, 'f', 4, 64))
	params.Set("current", "temperature_2m,relative_humidity_2m,apparent_temperature,is_day,precipitation,weather_code,cloud_cover,pressure_msl,wind_speed_10m,wind_direction_10m")
	params.Set("hourly", "temperature_2m,precipitation_probability,weather_code,is_day,wind_speed_10m,uv_index")
	params.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset,uv_index_max,precipitation_probability_max,wind_speed_10m_max")
	params.Set("timezone", "auto")
	params.Set("past_days", "7")
	params.Set("forecast_days", "7")
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Report{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Report{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Report{}, fmt.Errorf("%w: forecast status %d", ErrUpstream, resp.StatusCode)
	}

	var raw forecastResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return Report{}, fmt.Errorf("%w: decode forecast: %v", ErrUpstream, err)
	}

	isDay := raw.Current.IsDay == 1
	cond, icon := DescribeWMO(raw.Current.WeatherCode, isDay)

	loc.Timezone = raw.Timezone
	if loc.Name == "" {
		loc.Name = fmt.Sprintf("%.2f°, %.2f°", loc.Latitude, loc.Longitude)
	}

	allDaily := buildDaily(raw)
	history, daily := splitDailyHistory(allDaily, raw.Current.Time)

	return Report{
		Location:  loc,
		Timezone:  raw.Timezone,
		FetchedAt: time.Now().UTC(),
		Cached:    false,
		Current: CurrentConditions{
			Time:          raw.Current.Time,
			TemperatureC:  raw.Current.Temperature,
			ApparentTempC: raw.Current.ApparentTemp,
			Humidity:      raw.Current.Humidity,
			WindSpeedKmh:  raw.Current.WindSpeed,
			WindDirection: raw.Current.WindDirection,
			PressureHpa:   raw.Current.Pressure,
			CloudCover:    raw.Current.CloudCover,
			Precipitation: raw.Current.Precipitation,
			WeatherCode:   raw.Current.WeatherCode,
			Condition:     cond,
			Icon:          icon,
			IsDay:         isDay,
		},
		Hourly:  buildHourly(raw),
		Daily:   daily,
		History: history,
	}, nil
}

// splitDailyHistory separates past days (< todayDate) from today and upcoming forecast days.
func splitDailyHistory(all []DailyPoint, currentTime string) (history []DailyPoint, forecast []DailyPoint) {
	today := ""
	if len(currentTime) >= 10 {
		today = currentTime[:10]
	}
	if today == "" {
		return []DailyPoint{}, all
	}
	for _, d := range all {
		if d.Date < today {
			history = append(history, d)
		} else {
			forecast = append(forecast, d)
		}
	}
	if history == nil {
		history = []DailyPoint{}
	}
	if forecast == nil {
		forecast = []DailyPoint{}
	}
	return history, forecast
}

// fetchHistoricalArchive fetches the past 7 days from Open-Meteo's Archive API (used when MET Norway serves current/forecast).
func (c *Client) fetchHistoricalArchive(ctx context.Context, lat, lon float64) []DailyPoint {
	end := time.Now().UTC().AddDate(0, 0, -1)
	start := end.AddDate(0, 0, -6)

	u, err := url.Parse(defaultArchiveURL)
	if err != nil {
		return []DailyPoint{}
	}
	params := u.Query()
	params.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	params.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	params.Set("start_date", start.Format("2006-01-02"))
	params.Set("end_date", end.Format("2006-01-02"))
	params.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset,wind_speed_10m_max")
	params.Set("timezone", "auto")
	u.RawQuery = params.Encode()

	histCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(histCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return []DailyPoint{}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []DailyPoint{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return []DailyPoint{}
	}
	var raw forecastResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return []DailyPoint{}
	}
	return buildDaily(raw)
}

type metNorwayResponse struct {
	Properties struct {
		Timeseries []struct {
			Time string `json:"time"`
			Data struct {
				Instant struct {
					Details struct {
						AirPressure    float64 `json:"air_pressure_at_sea_level"`
						AirTemperature float64 `json:"air_temperature"`
						CloudFraction  float64 `json:"cloud_area_fraction"`
						Humidity       float64 `json:"relative_humidity"`
						WindDirection  float64 `json:"wind_from_direction"`
						WindSpeedMS    float64 `json:"wind_speed"`
					} `json:"details"`
				} `json:"instant"`
				Next1Hours *struct {
					Summary struct {
						SymbolCode string `json:"symbol_code"`
					} `json:"summary"`
					Details struct {
						Precipitation float64 `json:"precipitation_amount"`
					} `json:"details"`
				} `json:"next_1_hours"`
				Next6Hours *struct {
					Summary struct {
						SymbolCode string `json:"symbol_code"`
					} `json:"summary"`
					Details struct {
						Precipitation float64 `json:"precipitation_amount"`
					} `json:"details"`
				} `json:"next_6_hours"`
			} `json:"data"`
		} `json:"timeseries"`
	} `json:"properties"`
}

func (c *Client) fetchMetNorway(ctx context.Context, loc City) (Report, error) {
	u, err := url.Parse(c.fallbackURL)
	if err != nil {
		return Report{}, err
	}
	params := u.Query()
	params.Set("lat", strconv.FormatFloat(loc.Latitude, 'f', 4, 64))
	params.Set("lon", strconv.FormatFloat(loc.Longitude, 'f', 4, 64))
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Report{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Report{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Report{}, fmt.Errorf("met.no status %d", resp.StatusCode)
	}

	var raw metNorwayResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return Report{}, err
	}
	series := raw.Properties.Timeseries
	if len(series) == 0 {
		return Report{}, errors.New("empty met.no timeseries")
	}

	first := series[0]
	det := first.Data.Instant.Details
	sym := ""
	precip := 0.0
	if first.Data.Next1Hours != nil {
		sym = first.Data.Next1Hours.Summary.SymbolCode
		precip = first.Data.Next1Hours.Details.Precipitation
	} else if first.Data.Next6Hours != nil {
		sym = first.Data.Next6Hours.Summary.SymbolCode
		precip = first.Data.Next6Hours.Details.Precipitation
	}
	cond, icon, isDay := describeMetSymbol(sym)

	if loc.Name == "" {
		loc.Name = fmt.Sprintf("%.2f°, %.2f°", loc.Latitude, loc.Longitude)
	}
	loc.Timezone = "UTC"

	hourly := make([]HourlyPoint, 0, 24)
	for i := 0; i < len(series) && len(hourly) < 24; i++ {
		s := series[i]
		hSym := ""
		hPrecip := 0.0
		if s.Data.Next1Hours != nil {
			hSym = s.Data.Next1Hours.Summary.SymbolCode
			hPrecip = s.Data.Next1Hours.Details.Precipitation
		} else if s.Data.Next6Hours != nil {
			hSym = s.Data.Next6Hours.Summary.SymbolCode
			hPrecip = s.Data.Next6Hours.Details.Precipitation
		}
		hCond, hIcon, hDay := describeMetSymbol(hSym)
		pProb := 0
		if hPrecip > 0 {
			pProb = int(math.Min(100, math.Round(hPrecip*35+20)))
		}
		hourly = append(hourly, HourlyPoint{
			Time:         s.Time,
			TemperatureC: s.Data.Instant.Details.AirTemperature,
			PrecipProb:   pProb,
			Condition:    hCond,
			Icon:         hIcon,
			IsDay:        hDay,
			WindSpeedKmh: s.Data.Instant.Details.WindSpeedMS * 3.6,
		})
	}

	dayOrder := make([]string, 0, 7)
	dayMap := make(map[string]*DailyPoint)
	for _, s := range series {
		if len(s.Time) < 10 {
			continue
		}
		d := s.Time[:10]
		t := s.Data.Instant.Details.AirTemperature
		wKmh := s.Data.Instant.Details.WindSpeedMS * 3.6
		dSym := ""
		dPrecip := 0.0
		if s.Data.Next6Hours != nil {
			dSym = s.Data.Next6Hours.Summary.SymbolCode
			dPrecip = s.Data.Next6Hours.Details.Precipitation
		} else if s.Data.Next1Hours != nil {
			dSym = s.Data.Next1Hours.Summary.SymbolCode
			dPrecip = s.Data.Next1Hours.Details.Precipitation
		}
		dCond, dIcon, _ := describeMetSymbol(dSym)
		pProb := 0
		if dPrecip > 0 {
			pProb = int(math.Min(100, math.Round(dPrecip*30+20)))
		}

		dp, exists := dayMap[d]
		if !exists {
			if len(dayOrder) >= 7 {
				continue
			}
			dayOrder = append(dayOrder, d)
			dayMap[d] = &DailyPoint{
				Date:            d,
				TempMaxC:        t,
				TempMinC:        t,
				PrecipProbMax:   pProb,
				WindSpeedMaxKmh: wKmh,
				Sunrise:         d + "T06:00",
				Sunset:          d + "T18:00",
				Condition:       dCond,
				Icon:            dIcon,
			}
			continue
		}
		if t > dp.TempMaxC {
			dp.TempMaxC = t
		}
		if t < dp.TempMinC {
			dp.TempMinC = t
		}
		if pProb > dp.PrecipProbMax {
			dp.PrecipProbMax = pProb
		}
		if wKmh > dp.WindSpeedMaxKmh {
			dp.WindSpeedMaxKmh = wKmh
		}
	}

	daily := make([]DailyPoint, 0, len(dayOrder))
	for _, d := range dayOrder {
		daily = append(daily, *dayMap[d])
	}

	history := c.fetchHistoricalArchive(ctx, loc.Latitude, loc.Longitude)

	return Report{
		Location:  loc,
		Timezone:  "UTC",
		FetchedAt: time.Now().UTC(),
		Cached:    false,
		Current: CurrentConditions{
			Time:          first.Time,
			TemperatureC:  det.AirTemperature,
			ApparentTempC: det.AirTemperature,
			Humidity:      int(math.Round(det.Humidity)),
			WindSpeedKmh:  det.WindSpeedMS * 3.6,
			WindDirection: int(math.Round(det.WindDirection)),
			PressureHpa:   det.AirPressure,
			CloudCover:    int(math.Round(det.CloudFraction)),
			Precipitation: precip,
			Condition:     cond,
			Icon:          icon,
			IsDay:         isDay,
		},
		Hourly:  hourly,
		Daily:   daily,
		History: history,
	}, nil
}

func describeMetSymbol(sym string) (condition, icon string, isDay bool) {
	isDay = !strings.Contains(sym, "_night")
	switch {
	case strings.Contains(sym, "thunder"):
		return "Thunderstorm", "storm", isDay
	case strings.Contains(sym, "snow") || strings.Contains(sym, "sleet"):
		return "Snow", "snow", isDay
	case strings.Contains(sym, "rain"):
		return "Rain", "rain", isDay
	case strings.Contains(sym, "fog"):
		return "Fog", "fog", isDay
	case strings.Contains(sym, "clearsky"):
		if isDay {
			return "Clear sky", "clear-day", true
		}
		return "Clear night", "clear-night", false
	case strings.Contains(sym, "fair") || strings.Contains(sym, "partlycloudy"):
		if isDay {
			return "Partly cloudy", "partly-cloudy-day", true
		}
		return "Partly cloudy", "partly-cloudy-night", false
	default:
		return "Cloudy", "cloudy", isDay
	}
}

func buildHourly(raw forecastResponse) []HourlyPoint {
	n := len(raw.Hourly.Time)
	if n == 0 {
		return []HourlyPoint{}
	}
	startIdx := 0
	if raw.Current.Time != "" {
		currentHourPrefix := raw.Current.Time
		if len(currentHourPrefix) >= 13 {
			currentHourPrefix = currentHourPrefix[:13]
		}
		for i, t := range raw.Hourly.Time {
			if strings.HasPrefix(t, currentHourPrefix) {
				startIdx = i
				break
			}
		}
	}

	endIdx := startIdx + 24
	if endIdx > n {
		endIdx = n
	}

	out := make([]HourlyPoint, 0, endIdx-startIdx)
	for i := startIdx; i < endIdx; i++ {
		hDay := true
		if i < len(raw.Hourly.IsDay) && raw.Hourly.IsDay[i] != nil {
			hDay = *raw.Hourly.IsDay[i] == 1
		}
		code := 0
		if i < len(raw.Hourly.WeatherCode) && raw.Hourly.WeatherCode[i] != nil {
			code = *raw.Hourly.WeatherCode[i]
		}
		cond, icon := DescribeWMO(code, hDay)
		pt := HourlyPoint{
			Time:        raw.Hourly.Time[i],
			WeatherCode: code,
			Condition:   cond,
			Icon:        icon,
			IsDay:       hDay,
		}
		if i < len(raw.Hourly.Temperature) && raw.Hourly.Temperature[i] != nil {
			pt.TemperatureC = *raw.Hourly.Temperature[i]
		}
		if i < len(raw.Hourly.PrecipProb) && raw.Hourly.PrecipProb[i] != nil {
			pt.PrecipProb = *raw.Hourly.PrecipProb[i]
		}
		if i < len(raw.Hourly.WindSpeed) && raw.Hourly.WindSpeed[i] != nil {
			pt.WindSpeedKmh = *raw.Hourly.WindSpeed[i]
		}
		if i < len(raw.Hourly.UVIndex) && raw.Hourly.UVIndex[i] != nil {
			pt.UVIndex = *raw.Hourly.UVIndex[i]
		}
		out = append(out, pt)
	}
	return out
}

func buildDaily(raw forecastResponse) []DailyPoint {
	n := len(raw.Daily.Time)
	out := make([]DailyPoint, 0, n)
	for i := 0; i < n; i++ {
		code := 0
		if i < len(raw.Daily.WeatherCode) && raw.Daily.WeatherCode[i] != nil {
			code = *raw.Daily.WeatherCode[i]
		}
		cond, icon := DescribeWMO(code, true)
		pt := DailyPoint{
			Date:        raw.Daily.Time[i],
			WeatherCode: code,
			Condition:   cond,
			Icon:        icon,
		}
		if i < len(raw.Daily.TempMax) && raw.Daily.TempMax[i] != nil {
			pt.TempMaxC = *raw.Daily.TempMax[i]
		}
		if i < len(raw.Daily.TempMin) && raw.Daily.TempMin[i] != nil {
			pt.TempMinC = *raw.Daily.TempMin[i]
		}
		if i < len(raw.Daily.PrecipMax) && raw.Daily.PrecipMax[i] != nil {
			pt.PrecipProbMax = *raw.Daily.PrecipMax[i]
		}
		if i < len(raw.Daily.UVIndexMax) && raw.Daily.UVIndexMax[i] != nil {
			pt.UVIndexMax = *raw.Daily.UVIndexMax[i]
		}
		if i < len(raw.Daily.WindSpeedMax) && raw.Daily.WindSpeedMax[i] != nil {
			pt.WindSpeedMaxKmh = *raw.Daily.WindSpeedMax[i]
		}
		if i < len(raw.Daily.Sunrise) {
			pt.Sunrise = raw.Daily.Sunrise[i]
		}
		if i < len(raw.Daily.Sunset) {
			pt.Sunset = raw.Daily.Sunset[i]
		}
		out = append(out, pt)
	}
	return out
}

func cacheKey(lat, lon float64) string {
	rLat := math.Round(lat*100) / 100
	rLon := math.Round(lon*100) / 100
	return fmt.Sprintf("%.2f,%.2f", rLat, rLon)
}
