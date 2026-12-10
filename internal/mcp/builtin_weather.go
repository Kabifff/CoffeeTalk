// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The weather tools read the U.S. National Weather Service (api.weather.gov): free, no account,
// for places in the United States. Place names are found with Open-Meteo's free geocoder.

// WeatherBase and GeocodeBase are variables so tests can point them at a pretend server.
var (
	WeatherBase = "https://api.weather.gov"
	GeocodeBase = "https://geocoding-api.open-meteo.com/v1/search"
)

const weatherAgent = "CoffeeTalk (https://github.com/Kabifff/CoffeeTalk)"

var weatherClient = &http.Client{Timeout: 20 * time.Second}

func weatherServer() builtinServer {
	place := strProp(`Where: a U.S. place ("Saint Paul, MN", "55106") or "latitude,longitude"`)
	return builtinServer{Name: "weather", Tools: []builtinTool{
		{Name: "weather_forecast", ReadOnly: true,
			Description: "The National Weather Service forecast for a U.S. place: today, tonight and the next several days.",
			Schema:      schema(map[string]any{"place": place, "days": numProp("How many days ahead (1-7, default 3)")}, "place"),
			Run:         weatherForecast},
		{Name: "weather_hourly", ReadOnly: true,
			Description: "Hour-by-hour National Weather Service forecast for a U.S. place.",
			Schema:      schema(map[string]any{"place": place, "hours": numProp("How many hours (1-48, default 12)")}, "place"),
			Run:         weatherHourly},
		{Name: "weather_now", ReadOnly: true,
			Description: "Current conditions at the nearest National Weather Service station to a U.S. place.",
			Schema:      schema(map[string]any{"place": place}, "place"),
			Run:         weatherNow},
		{Name: "weather_alerts", ReadOnly: true,
			Description: `Active National Weather Service watches, warnings and advisories for a U.S. place, or a whole state ("MN").`,
			Schema:      schema(map[string]any{"place": strProp(`A U.S. place, "latitude,longitude", or a two-letter state code`)}, "place"),
			Run:         weatherAlerts},
	}}
}

func weatherGet(ctx context.Context, u string, out any) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", weatherAgent)
	req.Header.Set("Accept", "application/geo+json, application/json")
	resp, err := weatherClient.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach the weather service: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == 404 {
		return errors.New("the National Weather Service has no forecast there: it covers the United States")
	}
	if resp.StatusCode != 200 {
		var e struct {
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Detail != "" {
			return errors.New("the weather service said: " + e.Detail)
		}
		return fmt.Errorf("the weather service answered %s", resp.Status)
	}
	return json.Unmarshal(body, out)
}

var latLon = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)\s*,\s*(-?\d+(?:\.\d+)?)\s*$`)

// locate turns a place into coordinates and a name.
func locate(ctx context.Context, place string) (lat, lon float64, name string, err error) {
	place = strings.TrimSpace(place)
	if place == "" {
		return 0, 0, "", errors.New("say where")
	}
	if m := latLon.FindStringSubmatch(place); m != nil {
		lat, _ = strconv.ParseFloat(m[1], 64)
		lon, _ = strconv.ParseFloat(m[2], 64)
		return lat, lon, place, nil
	}
	// "Saint Paul, MN": look up the town, preferring the state given.
	town, state := place, ""
	if i := strings.LastIndex(place, ","); i > 0 {
		town, state = strings.TrimSpace(place[:i]), strings.ToUpper(strings.TrimSpace(place[i+1:]))
	}
	q := url.Values{"name": {town}, "count": {"10"}, "countryCode": {"US"}, "language": {"en"}, "format": {"json"}}
	var r struct {
		Results []struct {
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			Admin1    string  `json:"admin1"`
		} `json:"results"`
	}
	if err := weatherGet(ctx, GeocodeBase+"?"+q.Encode(), &r); err != nil {
		return 0, 0, "", err
	}
	if len(r.Results) == 0 {
		return 0, 0, "", fmt.Errorf("couldn't find %q in the United States: try \"Town, ST\" or a ZIP code", place)
	}
	best := r.Results[0]
	if state != "" {
		for _, c := range r.Results {
			if strings.EqualFold(c.Admin1, state) || strings.EqualFold(stateCodes[c.Admin1], state) {
				best = c
				break
			}
		}
	}
	return best.Latitude, best.Longitude, best.Name + ", " + best.Admin1, nil
}

type nwsPoint struct {
	Properties struct {
		Forecast            string `json:"forecast"`
		ForecastHourly      string `json:"forecastHourly"`
		ObservationStations string `json:"observationStations"`
		RelativeLocation    struct {
			Properties struct {
				City  string `json:"city"`
				State string `json:"state"`
			} `json:"properties"`
		} `json:"relativeLocation"`
	} `json:"properties"`
}

func point(ctx context.Context, place string) (*nwsPoint, string, error) {
	lat, lon, name, err := locate(ctx, place)
	if err != nil {
		return nil, "", err
	}
	var p nwsPoint
	if err := weatherGet(ctx, fmt.Sprintf("%s/points/%.4f,%.4f", WeatherBase, lat, lon), &p); err != nil {
		return nil, "", err
	}
	if rl := p.Properties.RelativeLocation.Properties; rl.City != "" && latLon.MatchString(place) {
		name = rl.City + ", " + rl.State
	}
	return &p, name, nil
}

type nwsPeriod struct {
	Name             string `json:"name"`
	StartTime        string `json:"startTime"`
	IsDaytime        bool   `json:"isDaytime"`
	Temperature      int    `json:"temperature"`
	TemperatureUnit  string `json:"temperatureUnit"`
	WindSpeed        string `json:"windSpeed"`
	WindDirection    string `json:"windDirection"`
	ShortForecast    string `json:"shortForecast"`
	DetailedForecast string `json:"detailedForecast"`
	Precip           struct {
		Value *float64 `json:"value"`
	} `json:"probabilityOfPrecipitation"`
}

func periods(ctx context.Context, u string) ([]nwsPeriod, error) {
	if u == "" {
		return nil, errors.New("the weather service has no forecast for that place")
	}
	var f struct {
		Properties struct {
			Periods []nwsPeriod `json:"periods"`
		} `json:"properties"`
	}
	if err := weatherGet(ctx, u, &f); err != nil {
		return nil, err
	}
	return f.Properties.Periods, nil
}

func weatherForecast(ctx context.Context, args map[string]any) (string, error) {
	p, name, err := point(ctx, argString(args, "place"))
	if err != nil {
		return "", err
	}
	ps, err := periods(ctx, p.Properties.Forecast)
	if err != nil {
		return "", err
	}
	days := int(math.Max(1, math.Min(7, argNumber(args, "days", 3))))
	var b strings.Builder
	fmt.Fprintf(&b, "National Weather Service forecast for %s:\n", name)
	for i, x := range ps {
		if i >= days*2 {
			break
		}
		fmt.Fprintf(&b, "\n%s: %s", x.Name, x.DetailedForecast)
		if x.Precip.Value != nil && *x.Precip.Value > 0 && !strings.Contains(x.DetailedForecast, "%") {
			fmt.Fprintf(&b, " Chance of precipitation %d%%.", int(*x.Precip.Value))
		}
	}
	return b.String(), nil
}

func weatherHourly(ctx context.Context, args map[string]any) (string, error) {
	p, name, err := point(ctx, argString(args, "place"))
	if err != nil {
		return "", err
	}
	ps, err := periods(ctx, p.Properties.ForecastHourly)
	if err != nil {
		return "", err
	}
	hours := int(math.Max(1, math.Min(48, argNumber(args, "hours", 12))))
	var b strings.Builder
	fmt.Fprintf(&b, "Hourly forecast for %s (local time):\n", name)
	for i, x := range ps {
		if i >= hours {
			break
		}
		when := x.StartTime
		if t, err := time.Parse(time.RFC3339, x.StartTime); err == nil {
			when = t.Format("Mon 3 PM")
		}
		rain := ""
		if x.Precip.Value != nil {
			rain = fmt.Sprintf(", %d%% chance of precipitation", int(*x.Precip.Value))
		}
		fmt.Fprintf(&b, "\n%s: %d°%s, %s, wind %s %s%s", when, x.Temperature, x.TemperatureUnit, x.ShortForecast, x.WindSpeed, x.WindDirection, rain)
	}
	return b.String(), nil
}

func weatherNow(ctx context.Context, args map[string]any) (string, error) {
	p, name, err := point(ctx, argString(args, "place"))
	if err != nil {
		return "", err
	}
	var st struct {
		Features []struct {
			Properties struct {
				StationIdentifier string `json:"stationIdentifier"`
				Name              string `json:"name"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := weatherGet(ctx, p.Properties.ObservationStations, &st); err != nil {
		return "", err
	}
	if len(st.Features) == 0 {
		return "", errors.New("no weather station near there")
	}
	s := st.Features[0].Properties
	type val struct {
		Value *float64 `json:"value"`
	}
	var o struct {
		Properties struct {
			Timestamp        string `json:"timestamp"`
			TextDescription  string `json:"textDescription"`
			Temperature      val    `json:"temperature"`
			Dewpoint         val    `json:"dewpoint"`
			WindDirection    val    `json:"windDirection"`
			WindSpeed        val    `json:"windSpeed"`
			WindGust         val    `json:"windGust"`
			RelativeHumidity val    `json:"relativeHumidity"`
			WindChill        val    `json:"windChill"`
			HeatIndex        val    `json:"heatIndex"`
			Pressure         val    `json:"barometricPressure"`
			Visibility       val    `json:"visibility"`
		} `json:"properties"`
	}
	if err := weatherGet(ctx, WeatherBase+"/stations/"+url.PathEscape(s.StationIdentifier)+"/observations/latest", &o); err != nil {
		return "", err
	}
	x := o.Properties
	f := func(c *float64) string { return fmt.Sprintf("%.0f°F (%.0f°C)", *c*9/5+32, *c) }
	mph := func(k *float64) string { return fmt.Sprintf("%.0f mph", *k/1.609) }
	var b strings.Builder
	fmt.Fprintf(&b, "Current conditions near %s, at %s (%s)", name, s.Name, s.StationIdentifier)
	if t, err := time.Parse(time.RFC3339, x.Timestamp); err == nil {
		fmt.Fprintf(&b, ", observed %s", t.Format("Jan 2 3:04 PM MST"))
	}
	b.WriteString(":\n")
	if x.TextDescription != "" {
		fmt.Fprintf(&b, "\n%s", x.TextDescription)
	}
	if x.Temperature.Value != nil {
		fmt.Fprintf(&b, "\nTemperature: %s", f(x.Temperature.Value))
	}
	if x.WindChill.Value != nil {
		fmt.Fprintf(&b, "\nWind chill: %s", f(x.WindChill.Value))
	}
	if x.HeatIndex.Value != nil {
		fmt.Fprintf(&b, "\nHeat index: %s", f(x.HeatIndex.Value))
	}
	if x.Dewpoint.Value != nil {
		fmt.Fprintf(&b, "\nDew point: %s", f(x.Dewpoint.Value))
	}
	if x.RelativeHumidity.Value != nil {
		fmt.Fprintf(&b, "\nHumidity: %.0f%%", *x.RelativeHumidity.Value)
	}
	if x.WindSpeed.Value != nil {
		fmt.Fprintf(&b, "\nWind: %s", mph(x.WindSpeed.Value))
		if x.WindDirection.Value != nil {
			fmt.Fprintf(&b, " from %s", compass(*x.WindDirection.Value))
		}
		if x.WindGust.Value != nil {
			fmt.Fprintf(&b, ", gusting to %s", mph(x.WindGust.Value))
		}
	}
	if x.Pressure.Value != nil {
		fmt.Fprintf(&b, "\nPressure: %.2f inHg", *x.Pressure.Value/3386.39)
	}
	if x.Visibility.Value != nil {
		fmt.Fprintf(&b, "\nVisibility: %.1f miles", *x.Visibility.Value/1609.34)
	}
	return b.String(), nil
}

func compass(deg float64) string {
	dirs := []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}
	return dirs[int(math.Mod(deg+11.25+360, 360)/22.5)%16]
}

var stateCode = regexp.MustCompile(`^[A-Za-z]{2}$`)

func weatherAlerts(ctx context.Context, args map[string]any) (string, error) {
	place := strings.TrimSpace(argString(args, "place"))
	var q, name string
	if stateCode.MatchString(place) {
		q, name = "area="+strings.ToUpper(place), strings.ToUpper(place)
	} else {
		lat, lon, n, err := locate(ctx, place)
		if err != nil {
			return "", err
		}
		q, name = fmt.Sprintf("point=%.4f,%.4f", lat, lon), n
	}
	var a struct {
		Features []struct {
			Properties struct {
				Event       string `json:"event"`
				Headline    string `json:"headline"`
				Severity    string `json:"severity"`
				AreaDesc    string `json:"areaDesc"`
				Description string `json:"description"`
				Instruction string `json:"instruction"`
				Ends        string `json:"ends"`
				Expires     string `json:"expires"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := weatherGet(ctx, WeatherBase+"/alerts/active?"+q, &a); err != nil {
		return "", err
	}
	if len(a.Features) == 0 {
		return "No active weather alerts for " + name + ".", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d active weather alert(s) for %s:\n", len(a.Features), name)
	for i, f := range a.Features {
		if i >= 10 {
			fmt.Fprintf(&b, "\n…and %d more.", len(a.Features)-10)
			break
		}
		p := f.Properties
		fmt.Fprintf(&b, "\n%s (%s): %s", p.Event, p.Severity, p.Headline)
		if p.AreaDesc != "" && stateCode.MatchString(place) {
			fmt.Fprintf(&b, "\nAreas: %s", p.AreaDesc)
		}
		if p.Instruction != "" {
			fmt.Fprintf(&b, "\nWhat to do: %s", strings.Join(strings.Fields(p.Instruction), " "))
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

// stateCodes turns state names (as the geocoder gives them) into two-letter codes.
var stateCodes = map[string]string{
	"Alabama": "AL", "Alaska": "AK", "Arizona": "AZ", "Arkansas": "AR", "California": "CA", "Colorado": "CO", "Connecticut": "CT",
	"Delaware": "DE", "District of Columbia": "DC", "Florida": "FL", "Georgia": "GA", "Hawaii": "HI", "Idaho": "ID", "Illinois": "IL",
	"Indiana": "IN", "Iowa": "IA", "Kansas": "KS", "Kentucky": "KY", "Louisiana": "LA", "Maine": "ME", "Maryland": "MD",
	"Massachusetts": "MA", "Michigan": "MI", "Minnesota": "MN", "Mississippi": "MS", "Missouri": "MO", "Montana": "MT",
	"Nebraska": "NE", "Nevada": "NV", "New Hampshire": "NH", "New Jersey": "NJ", "New Mexico": "NM", "New York": "NY",
	"North Carolina": "NC", "North Dakota": "ND", "Ohio": "OH", "Oklahoma": "OK", "Oregon": "OR", "Pennsylvania": "PA",
	"Rhode Island": "RI", "South Carolina": "SC", "South Dakota": "SD", "Tennessee": "TN", "Texas": "TX", "Utah": "UT",
	"Vermont": "VT", "Virginia": "VA", "Washington": "WA", "West Virginia": "WV", "Wisconsin": "WI", "Wyoming": "WY",
	"Puerto Rico": "PR", "Guam": "GU",
}
