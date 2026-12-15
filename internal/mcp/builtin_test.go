// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEvaluate(t *testing.T) {
	good := map[string]float64{
		"1 + 2 * 3":           7,
		"(1 + 2) * 3":         9,
		"2 ^ 3 ^ 2":           512,
		"2**10":               1024,
		"-2 ^ 2":              -4,
		"10 % 4":              2,
		"sqrt(16) + abs(-3)":  7,
		"2pi":                 2 * math.Pi,
		"3(4 + 1)":            15,
		"max(1, 7, 3)":        7,
		"min(4; 2)":           2,
		"round(3.14159, 2)":   3.14,
		"5!":                  120,
		"factorial(6)":        720,
		"log(1000)":           3,
		"ln(e)":               1,
		"1.5e3 / 3":           500,
		"1_000_000 / 1000":    1000,
		"hypot(3, 4)":         5,
		"sin(0) + cos(0)":     1,
		"avg(2, 4, 6)":        4,
		"12 × 3 ÷ 4 − 1":      8,
		"  7  ":               7,
		"deg(pi)":             180,
		"floor(2.7)+ceil(.2)": 3,
	}
	for expr, want := range good {
		got, err := Evaluate(expr)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v (%v), want %v", expr, got, err, want)
		}
	}
	for _, bad := range []string{"", "1 +", "(2", "1 / 0", "sqrt(-1)", "foo(2)", "2 $ 3", "os.exit(1)", "log(0)", "x", strings.Repeat("(", 500) + "1" + strings.Repeat(")", 500)} {
		if v, err := Evaluate(bad); err == nil {
			t.Errorf("%q should fail, got %v", bad, v)
		}
	}
}

func TestConvertUnits(t *testing.T) {
	cases := []struct {
		v        float64
		from, to string
		want     float64
	}{
		{100, "c", "f", 212},
		{32, "°F", "celsius", 0},
		{0, "c", "k", 273.15},
		{1, "mi", "km", 1.609344},
		{1, "lb", "g", 453.59237},
		{3, "tsp", "tbsp", 1},
		{1, "gal", "l", 3.785411784},
		{60, "mph", "kph", 96.56064},
		{1, "acre", "sqft", 43560},
		{1, "kwh", "j", 3.6e6},
		{1, "gib", "mib", 1024},
		{2, "hours", "min", 120},
		{29.92, "inhg", "hpa", 1013.2075},
	}
	for _, c := range cases {
		got, err := ConvertUnits(c.v, c.from, c.to)
		if err != nil || math.Abs(got-c.want) > 1e-3*math.Max(1, math.Abs(c.want)) {
			t.Errorf("%v %s → %s = %v (%v), want %v", c.v, c.from, c.to, got, err, c.want)
		}
	}
	for _, bad := range [][2]string{{"kg", "m"}, {"c", "kg"}, {"furlong", "m"}} {
		if _, err := ConvertUnits(1, bad[0], bad[1]); err == nil {
			t.Errorf("%s → %s should fail", bad[0], bad[1])
		}
	}
}

// fakeWeather pretends to be api.weather.gov and the geocoder.
func fakeWeather(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/geo", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "Saint Paul" {
			fmt.Fprint(w, `{}`)
			return
		}
		fmt.Fprint(w, `{"results":[{"name":"Saint Paul","latitude":45.1,"longitude":-87.0,"admin1":"Alaska"},
			{"name":"Saint Paul","latitude":44.9442,"longitude":-93.0936,"admin1":"Minnesota"}]}`)
	})
	mux.HandleFunc("/points/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			http.Error(w, "need a User-Agent", 403)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "44.9442,-93.0936") {
			w.WriteHeader(404)
			fmt.Fprint(w, `{"detail":"Unable to provide data for requested point"}`)
			return
		}
		fmt.Fprintf(w, `{"properties":{"forecast":"%[1]s/gridpoints/MPX/1/1/forecast","forecastHourly":"%[1]s/gridpoints/MPX/1/1/forecast/hourly",
			"observationStations":"%[1]s/gridpoints/MPX/1/1/stations","relativeLocation":{"properties":{"city":"Saint Paul","state":"MN"}}}}`, base)
	})
	mux.HandleFunc("/gridpoints/MPX/1/1/forecast", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"properties":{"periods":[
			{"name":"Today","temperature":20,"temperatureUnit":"F","detailedForecast":"Snow likely. High near 20.","probabilityOfPrecipitation":{"value":70}},
			{"name":"Tonight","temperature":5,"temperatureUnit":"F","detailedForecast":"Clear and cold.","probabilityOfPrecipitation":{"value":null}},
			{"name":"Friday","temperature":15,"temperatureUnit":"F","detailedForecast":"Sunny.","probabilityOfPrecipitation":{"value":0}}]}}`)
	})
	mux.HandleFunc("/gridpoints/MPX/1/1/forecast/hourly", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"properties":{"periods":[
			{"startTime":"2026-12-10T14:00:00-06:00","temperature":19,"temperatureUnit":"F","windSpeed":"10 mph","windDirection":"NW","shortForecast":"Light Snow","probabilityOfPrecipitation":{"value":60}}]}}`)
	})
	mux.HandleFunc("/gridpoints/MPX/1/1/stations", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"features":[{"properties":{"stationIdentifier":"KSTP","name":"St. Paul Downtown Airport"}}]}`)
	})
	mux.HandleFunc("/stations/KSTP/observations/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"properties":{"timestamp":"2026-12-10T19:53:00+00:00","textDescription":"Light Snow",
			"temperature":{"value":-5},"dewpoint":{"value":-8},"windDirection":{"value":315},"windSpeed":{"value":16.09},
			"windGust":{"value":null},"relativeHumidity":{"value":80},"windChill":{"value":-11},"heatIndex":{"value":null},
			"barometricPressure":{"value":101600},"visibility":{"value":4828}}}`)
	})
	mux.HandleFunc("/alerts/active", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("area") == "MN" || r.URL.Query().Get("point") == "44.9442,-93.0936" {
			fmt.Fprint(w, `{"features":[{"properties":{"event":"Winter Weather Advisory","severity":"Moderate",
				"headline":"Winter Weather Advisory until 6 PM","areaDesc":"Ramsey; Hennepin","instruction":"Slow down\nand use caution."}}]}`)
			return
		}
		fmt.Fprint(w, `{"features":[]}`)
	})
	srv := httptest.NewServer(mux)
	base = srv.URL
	oldW, oldG := WeatherBase, GeocodeBase
	WeatherBase, GeocodeBase = srv.URL, srv.URL+"/geo"
	t.Cleanup(func() { WeatherBase, GeocodeBase = oldW, oldG; srv.Close() })
	return srv
}

func TestWeatherTools(t *testing.T) {
	fakeWeather(t)
	ctx := context.Background()
	run := func(name string, args map[string]any) (string, error) {
		for _, tl := range weatherServer().Tools {
			if tl.Name == name {
				return tl.Run(ctx, args)
			}
		}
		t.Fatalf("no tool %s", name)
		return "", nil
	}
	out, err := run("weather_forecast", map[string]any{"place": "Saint Paul, MN", "days": 1})
	if err != nil || !strings.Contains(out, "Saint Paul, Minnesota") || !strings.Contains(out, "Snow likely") || !strings.Contains(out, "70%") || strings.Contains(out, "Friday") {
		t.Fatalf("forecast: %v\n%s", err, out)
	}
	out, err = run("weather_hourly", map[string]any{"place": "44.9442,-93.0936"})
	if err != nil || !strings.Contains(out, "Saint Paul, MN") || !strings.Contains(out, "19°F") || !strings.Contains(out, "Light Snow") {
		t.Fatalf("hourly: %v\n%s", err, out)
	}
	out, err = run("weather_now", map[string]any{"place": "Saint Paul, MN"})
	if err != nil || !strings.Contains(out, "23°F") || !strings.Contains(out, "Wind chill: 12°F") || !strings.Contains(out, "10 mph from NW") || !strings.Contains(out, "30.00 inHg") {
		t.Fatalf("now: %v\n%s", err, out)
	}
	out, err = run("weather_alerts", map[string]any{"place": "mn"})
	if err != nil || !strings.Contains(out, "Winter Weather Advisory") || !strings.Contains(out, "Slow down and use caution.") {
		t.Fatalf("alerts: %v\n%s", err, out)
	}
	if out, err = run("weather_alerts", map[string]any{"place": "WI"}); err != nil || !strings.Contains(out, "No active") {
		t.Fatalf("no alerts: %v %s", err, out)
	}
	if _, err = run("weather_forecast", map[string]any{"place": "Atlantis"}); err == nil {
		t.Fatal("unknown place should fail")
	}
	if _, err = run("weather_forecast", map[string]any{"place": "51.5,-0.12"}); err == nil || !strings.Contains(err.Error(), "United States") {
		t.Fatalf("outside the U.S. should explain: %v", err)
	}
}

// The built-in servers go through the same manager and protocol as any other tool server.
func TestBuiltinServers(t *testing.T) {
	fakeWeather(t)
	m := New(t.TempDir(), true, &memSettings{m: map[string]string{}}) // as on a phone: still works
	defer m.StopAll()
	if _, err := m.SaveConfigs([]Config{{Name: "Nope", Transport: "builtin", Command: "rm"}}); err == nil {
		t.Fatal("unknown built-in should be refused")
	}
	if _, err := m.SaveConfigs([]Config{
		{Name: "Weather", Transport: "builtin", Command: "weather", Enabled: true},
		{Name: "Calculator", Transport: "builtin", Command: "calculator", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tools := m.Tools(ctx, true, 5*time.Second)
	if len(tools) != 6 {
		t.Fatalf("want 6 tools, got %d: %+v %+v", len(tools), tools, m.Statuses())
	}
	for _, tl := range tools {
		if !tl.ReadOnly {
			t.Fatalf("%s should be marked read-only", tl.Name)
		}
		var sch map[string]any
		if json.Unmarshal(tl.Schema, &sch) != nil || sch["type"] != "object" {
			t.Fatalf("%s schema: %s", tl.Name, tl.Schema)
		}
		switch tl.Original {
		case "calculate":
			text, isErr, err := m.Call(ctx, tl, json.RawMessage(`{"expression":"(2+3)*4"}`))
			if err != nil || isErr || text != "(2+3)*4 = 20" {
				t.Fatalf("calculate: %q %v %v", text, isErr, err)
			}
			text, isErr, err = m.Call(ctx, tl, json.RawMessage(`{"expression":"1/0"}`))
			if err != nil || !isErr || !strings.Contains(text, "divide by zero") {
				t.Fatalf("divide by zero: %q %v %v", text, isErr, err)
			}
		case "convert_units":
			text, isErr, err := m.Call(ctx, tl, json.RawMessage(`{"value":"5","from":"km","to":"mi"}`))
			if err != nil || isErr || !strings.HasPrefix(text, "5 km = 3.10685596") {
				t.Fatalf("convert: %q %v %v", text, isErr, err)
			}
		case "weather_alerts":
			text, isErr, err := m.Call(ctx, tl, json.RawMessage(`{"place":"MN"}`))
			if err != nil || isErr || !strings.Contains(text, "Winter Weather Advisory") {
				t.Fatalf("alerts: %q %v %v", text, isErr, err)
			}
		}
	}
}

func TestPresetsAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Presets {
		if p.ID == "" || seen[p.ID] || p.Name == "" || p.About == "" || p.Homepage == "" {
			t.Fatalf("preset %+v is missing something", p)
		}
		seen[p.ID] = true
		if !slices.Contains(Categories, p.Category) {
			t.Fatalf("%s has no category (or one that isn't listed in Categories)", p.ID)
		}
		keys := map[string]bool{}
		for _, in := range p.Inputs {
			keys[in.Key] = true
		}
		// Every {placeholder} must be one of the preset's inputs (or {data}, filled in by the manager).
		var all []string
		all = append(all, p.Args...)
		all = append(all, p.URL)
		for _, v := range p.Env {
			all = append(all, v)
		}
		for _, v := range p.Headers {
			all = append(all, v)
		}
		for _, s := range all {
			for _, part := range strings.Split(s, "{")[1:] {
				k := part[:strings.Index(part, "}")]
				if k != "data" && !keys[k] {
					t.Fatalf("%s uses {%s} but doesn't ask for it", p.ID, k)
				}
			}
		}
		switch p.Transport {
		case "builtin":
			if !IsBuiltin(p.Command) {
				t.Fatalf("%s: no built-in %q", p.ID, p.Command)
			}
		case "http":
			if !strings.HasPrefix(p.URL, "http") && !strings.HasPrefix(p.URL, "{") {
				t.Fatalf("%s: bad address %q", p.ID, p.URL)
			}
		case "stdio":
			if p.Command == "" {
				t.Fatalf("%s: no command", p.ID)
			}
		default:
			t.Fatalf("%s: transport %q", p.ID, p.Transport)
		}
	}
	for _, want := range []string{"homeassistant", "github", "cloudflare", "sqlite", "weather", "calculator"} {
		if !seen[want] {
			t.Fatalf("missing preset %s", want)
		}
	}
}
