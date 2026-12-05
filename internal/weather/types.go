package weather

import "time"

// City represents a geocoded location returned by the city search endpoint.
type City struct {
	Name        string  `json:"name"`
	Region      string  `json:"region,omitempty"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	Latitude    float64 `json:"lat"`
	Longitude   float64 `json:"lon"`
	Timezone    string  `json:"timezone"`
}

// CurrentConditions captures real-time atmospheric observations.
type CurrentConditions struct {
	Time          string  `json:"time"`
	TemperatureC  float64 `json:"temperatureC"`
	ApparentTempC float64 `json:"apparentTempC"`
	Humidity      int     `json:"humidity"`
	WindSpeedKmh  float64 `json:"windSpeedKmh"`
	WindDirection int     `json:"windDirection"`
	PressureHpa   float64 `json:"pressureHpa"`
	CloudCover    int     `json:"cloudCover"`
	Precipitation float64 `json:"precipitationMm"`
	WeatherCode   int     `json:"weatherCode"`
	Condition     string  `json:"condition"`
	Icon          string  `json:"icon"`
	IsDay         bool    `json:"isDay"`
}

// HourlyPoint is a single hour in the 24-hour forecast curve.
type HourlyPoint struct {
	Time          string  `json:"time"`
	TemperatureC  float64 `json:"temperatureC"`
	PrecipProb    int     `json:"precipProb"`
	WeatherCode   int     `json:"weatherCode"`
	Condition     string  `json:"condition"`
	Icon          string  `json:"icon"`
	IsDay         bool    `json:"isDay"`
	WindSpeedKmh  float64 `json:"windSpeedKmh"`
	UVIndex       float64 `json:"uvIndex"`
}

// DailyPoint is one day in the 7-day forecast.
type DailyPoint struct {
	Date            string  `json:"date"`
	TempMaxC        float64 `json:"tempMaxC"`
	TempMinC        float64 `json:"tempMinC"`
	PrecipProbMax   int     `json:"precipProbMax"`
	UVIndexMax      float64 `json:"uvIndexMax"`
	WindSpeedMaxKmh float64 `json:"windSpeedMaxKmh"`
	Sunrise         string  `json:"sunrise"`
	Sunset          string  `json:"sunset"`
	WeatherCode     int     `json:"weatherCode"`
	Condition       string  `json:"condition"`
	Icon            string  `json:"icon"`
}

// Report is the complete weather payload returned to clients.
type Report struct {
	Location  City              `json:"location"`
	Timezone  string            `json:"timezone"`
	FetchedAt time.Time         `json:"fetchedAt"`
	Cached    bool              `json:"cached"`
	Current   CurrentConditions `json:"current"`
	Hourly    []HourlyPoint     `json:"hourly"`
	Daily     []DailyPoint      `json:"daily"`
	History   []DailyPoint      `json:"history"`
}

// DescribeWMO maps WMO weather interpretation codes to human-readable labels and icon keys.
func DescribeWMO(code int, isDay bool) (condition string, icon string) {
	switch code {
	case 0:
		if isDay {
			return "Clear sky", "clear-day"
		}
		return "Clear night", "clear-night"
	case 1:
		if isDay {
			return "Mainly clear", "partly-cloudy-day"
		}
		return "Mainly clear", "partly-cloudy-night"
	case 2:
		if isDay {
			return "Partly cloudy", "partly-cloudy-day"
		}
		return "Partly cloudy", "partly-cloudy-night"
	case 3:
		return "Overcast", "cloudy"
	case 45, 48:
		return "Fog", "fog"
	case 51, 53, 55:
		return "Drizzle", "drizzle"
	case 56, 57:
		return "Freezing drizzle", "drizzle"
	case 61, 63, 65:
		return "Rain", "rain"
	case 66, 67:
		return "Freezing rain", "rain"
	case 71, 73, 75, 77:
		return "Snow", "snow"
	case 80, 81, 82:
		return "Rain showers", "rain"
	case 85, 86:
		return "Snow showers", "snow"
	case 95:
		return "Thunderstorm", "storm"
	case 96, 99:
		return "Thunderstorm with hail", "storm"
	default:
		return "Cloudy", "cloudy"
	}
}
