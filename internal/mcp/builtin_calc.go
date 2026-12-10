// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// The calculator works out arithmetic exactly instead of letting the model guess, and converts units.

func calculatorServer() builtinServer {
	return builtinServer{Name: "calculator", Tools: []builtinTool{
		{Name: "calculate", ReadOnly: true,
			Description: "Work out a math expression exactly. Supports + - * / ^ % (remainder), parentheses, " +
				"sqrt, cbrt, abs, round, floor, ceil, sin, cos, tan, asin, acos, atan (radians), log (base 10), ln, log2, exp, " +
				"min, max, hypot, pow, factorial, and the constants pi and e. Use it for any arithmetic rather than doing it in your head.",
			Schema: schema(map[string]any{"expression": strProp(`The expression, for example "(3.5 * 12) ^ 2 / sqrt(7)"`)}, "expression"),
			Run: func(_ context.Context, args map[string]any) (string, error) {
				expr := argString(args, "expression")
				v, err := Evaluate(expr)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("%s = %s", strings.TrimSpace(expr), formatNumber(v)), nil
			}},
		{Name: "convert_units", ReadOnly: true,
			Description: "Convert a measurement between units: length (mm cm m km in ft yd mi nmi), mass (mg g kg oz lb st ton tonne), " +
				"volume (ml l tsp tbsp floz cup pt qt gal), temperature (c f k), speed (mps kph mph knot), area (sqft sqm acre hectare sqmi sqkm), " +
				"pressure (pa kpa hpa bar psi inhg mmhg atm), energy (j kj cal kcal wh kwh btu), power (w kw hp), data (b kb mb gb tb kib mib gib tib), " +
				"time (s min h day week year).",
			Schema: schema(map[string]any{
				"value": numProp("The amount"),
				"from":  strProp("The unit to convert from"),
				"to":    strProp("The unit to convert to"),
			}, "value", "from", "to"),
			Run: func(_ context.Context, args map[string]any) (string, error) {
				v := argNumber(args, "value", math.NaN())
				if math.IsNaN(v) {
					return "", errors.New("give a number to convert")
				}
				from, to := argString(args, "from"), argString(args, "to")
				r, err := ConvertUnits(v, from, to)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("%s %s = %s %s", formatNumber(v), from, formatNumber(r), to), nil
			}},
	}}
}

func formatNumber(v float64) string {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return fmt.Sprint(v)
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	s := strconv.FormatFloat(v, 'g', 12, 64)
	return s
}

// Evaluate works out a math expression. It is a small parser, not a script runner.
func Evaluate(expr string) (float64, error) {
	p := &calcParser{src: []rune(expr)}
	if strings.TrimSpace(expr) == "" {
		return 0, errors.New("the expression is empty")
	}
	if len(p.src) > 2000 {
		return 0, errors.New("the expression is too long")
	}
	v, err := p.sum()
	if err != nil {
		return 0, err
	}
	p.space()
	if p.i < len(p.src) {
		return 0, fmt.Errorf("didn't understand %q", string(p.src[p.i:]))
	}
	if math.IsNaN(v) {
		return 0, errors.New("the answer is undefined")
	}
	return v, nil
}

type calcParser struct {
	src   []rune
	i     int
	depth int
}

func (p *calcParser) space() {
	for p.i < len(p.src) && unicode.IsSpace(p.src[p.i]) {
		p.i++
	}
}

func (p *calcParser) peek() rune {
	p.space()
	if p.i < len(p.src) {
		return p.src[p.i]
	}
	return 0
}

func (p *calcParser) sum() (float64, error) {
	v, err := p.product()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '+':
			p.i++
			w, err := p.product()
			if err != nil {
				return 0, err
			}
			v += w
		case '-', '−':
			p.i++
			w, err := p.product()
			if err != nil {
				return 0, err
			}
			v -= w
		default:
			return v, nil
		}
	}
}

func (p *calcParser) product() (float64, error) {
	v, err := p.unary()
	if err != nil {
		return 0, err
	}
	for {
		switch c := p.peek(); c {
		case '*', '×', '/', '÷', '%':
			p.i++
			w, err := p.unary()
			if err != nil {
				return 0, err
			}
			switch c {
			case '*', '×':
				v *= w
			case '%':
				if w == 0 {
					return 0, errors.New("can't take a remainder after dividing by zero")
				}
				v = math.Mod(v, w)
			default:
				if w == 0 {
					return 0, errors.New("can't divide by zero")
				}
				v /= w
			}
		default:
			// "2pi" or "3(4+1)": a number right before a name or parenthesis multiplies.
			if c == '(' || unicode.IsLetter(c) {
				w, err := p.unary()
				if err != nil {
					return 0, err
				}
				v *= w
				continue
			}
			return v, nil
		}
	}
}

func (p *calcParser) unary() (float64, error) {
	switch p.peek() {
	case '-', '−':
		p.i++
		v, err := p.unary()
		return -v, err
	case '+':
		p.i++
		return p.unary()
	}
	return p.power()
}

func (p *calcParser) power() (float64, error) {
	base, err := p.atom()
	if err != nil {
		return 0, err
	}
	for p.peek() == '!' {
		p.i++
		if base, err = factorial(base); err != nil {
			return 0, err
		}
	}
	if c := p.peek(); c == '^' || (c == '*' && p.i+1 < len(p.src) && p.src[p.i+1] == '*') {
		if c == '*' {
			p.i++
		}
		p.i++
		exp, err := p.unary() // right-associative: 2^3^2 = 2^9
		if err != nil {
			return 0, err
		}
		return math.Pow(base, exp), nil
	}
	return base, nil
}

func (p *calcParser) atom() (float64, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 200 {
		return 0, errors.New("the expression is nested too deeply")
	}
	c := p.peek()
	switch {
	case c == '(':
		p.i++
		v, err := p.sum()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("a parenthesis isn't closed")
		}
		p.i++
		return v, nil
	case unicode.IsDigit(c) || c == '.':
		start := p.i
		for p.i < len(p.src) && (unicode.IsDigit(p.src[p.i]) || p.src[p.i] == '.' || p.src[p.i] == '_') {
			p.i++
		}
		// Scientific notation: 1.5e3
		if p.i < len(p.src) && (p.src[p.i] == 'e' || p.src[p.i] == 'E') {
			j := p.i + 1
			if j < len(p.src) && (p.src[j] == '+' || p.src[j] == '-') {
				j++
			}
			if j < len(p.src) && unicode.IsDigit(p.src[j]) {
				p.i = j
				for p.i < len(p.src) && unicode.IsDigit(p.src[p.i]) {
					p.i++
				}
			}
		}
		text := strings.ReplaceAll(string(p.src[start:p.i]), "_", "")
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return 0, fmt.Errorf("%q isn't a number", text)
		}
		return v, nil
	case unicode.IsLetter(c) || c == 'π':
		start := p.i
		for p.i < len(p.src) && (unicode.IsLetter(p.src[p.i]) || unicode.IsDigit(p.src[p.i]) || p.src[p.i] == '_') {
			p.i++
		}
		name := strings.ToLower(string(p.src[start:p.i]))
		switch name {
		case "pi", "π":
			return math.Pi, nil
		case "e":
			return math.E, nil
		case "tau":
			return 2 * math.Pi, nil
		case "phi":
			return (1 + math.Sqrt(5)) / 2, nil
		}
		if p.peek() != '(' {
			return 0, fmt.Errorf("don't know %q", name)
		}
		p.i++
		var args []float64
		if p.peek() != ')' {
			for {
				v, err := p.sum()
				if err != nil {
					return 0, err
				}
				args = append(args, v)
				if p.peek() == ',' || p.peek() == ';' {
					p.i++
					continue
				}
				break
			}
		}
		if p.peek() != ')' {
			return 0, fmt.Errorf("%s( isn't closed", name)
		}
		p.i++
		return callFunc(name, args)
	case c == 0:
		return 0, errors.New("the expression ends too soon")
	}
	return 0, fmt.Errorf("didn't understand %q", string(c))
}

func callFunc(name string, a []float64) (float64, error) {
	one := map[string]func(float64) float64{
		"sqrt": math.Sqrt, "cbrt": math.Cbrt, "abs": math.Abs, "floor": math.Floor, "ceil": math.Ceil,
		"sin": math.Sin, "cos": math.Cos, "tan": math.Tan, "asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
		"sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
		"log": math.Log10, "log10": math.Log10, "ln": math.Log, "log2": math.Log2, "exp": math.Exp, "trunc": math.Trunc,
		"sign": func(x float64) float64 {
			switch {
			case x > 0:
				return 1
			case x < 0:
				return -1
			}
			return 0
		},
		"deg": func(x float64) float64 { return x * 180 / math.Pi },
		"rad": func(x float64) float64 { return x * math.Pi / 180 },
	}
	if f, ok := one[name]; ok {
		if len(a) != 1 {
			return 0, fmt.Errorf("%s takes one number", name)
		}
		if name == "sqrt" && a[0] < 0 {
			return 0, errors.New("can't take the square root of a negative number")
		}
		if (name == "log" || name == "log10" || name == "ln" || name == "log2") && a[0] <= 0 {
			return 0, errors.New("logarithms need a number above zero")
		}
		return f(a[0]), nil
	}
	switch name {
	case "round":
		if len(a) == 1 {
			return math.Round(a[0]), nil
		}
		if len(a) == 2 {
			m := math.Pow(10, math.Trunc(a[1]))
			return math.Round(a[0]*m) / m, nil
		}
		return 0, errors.New("round takes a number and, if you like, how many decimal places")
	case "min", "max":
		if len(a) == 0 {
			return 0, fmt.Errorf("%s needs at least one number", name)
		}
		v := a[0]
		for _, x := range a[1:] {
			if name == "min" {
				v = math.Min(v, x)
			} else {
				v = math.Max(v, x)
			}
		}
		return v, nil
	case "hypot", "pow", "atan2", "mod":
		if len(a) != 2 {
			return 0, fmt.Errorf("%s takes two numbers", name)
		}
		switch name {
		case "hypot":
			return math.Hypot(a[0], a[1]), nil
		case "pow":
			return math.Pow(a[0], a[1]), nil
		case "atan2":
			return math.Atan2(a[0], a[1]), nil
		}
		if a[1] == 0 {
			return 0, errors.New("can't take a remainder after dividing by zero")
		}
		return math.Mod(a[0], a[1]), nil
	case "factorial", "fact":
		if len(a) != 1 {
			return 0, errors.New("factorial takes one number")
		}
		return factorial(a[0])
	case "avg", "mean", "sum":
		if len(a) == 0 {
			return 0, fmt.Errorf("%s needs at least one number", name)
		}
		s := 0.0
		for _, x := range a {
			s += x
		}
		if name == "sum" {
			return s, nil
		}
		return s / float64(len(a)), nil
	}
	return 0, fmt.Errorf("don't know the function %q", name)
}

func factorial(n float64) (float64, error) {
	if n < 0 || n != math.Trunc(n) {
		return 0, errors.New("factorial needs a whole number, zero or more")
	}
	if n > 170 {
		return math.Inf(1), nil
	}
	v := 1.0
	for i := 2.0; i <= n; i++ {
		v *= i
	}
	return v, nil
}

// unit factors convert to a base unit for each kind of measurement.
type unitDef struct {
	kind   string
	factor float64
}

var units = func() map[string]unitDef {
	m := map[string]unitDef{}
	add := func(kind string, factor float64, names ...string) {
		for _, n := range names {
			m[n] = unitDef{kind, factor}
		}
	}
	// length, in meters
	add("length", 0.001, "mm", "millimeter", "millimeters", "millimetre", "millimetres")
	add("length", 0.01, "cm", "centimeter", "centimeters", "centimetre", "centimetres")
	add("length", 1, "m", "meter", "meters", "metre", "metres")
	add("length", 1000, "km", "kilometer", "kilometers", "kilometre", "kilometres")
	add("length", 0.0254, "in", "inch", "inches", `"`)
	add("length", 0.3048, "ft", "foot", "feet", "'")
	add("length", 0.9144, "yd", "yard", "yards")
	add("length", 1609.344, "mi", "mile", "miles")
	add("length", 1852, "nmi", "nautical mile", "nautical miles")
	// mass, in grams
	add("mass", 0.001, "mg", "milligram", "milligrams")
	add("mass", 1, "g", "gram", "grams")
	add("mass", 1000, "kg", "kilogram", "kilograms", "kilo", "kilos")
	add("mass", 28.349523125, "oz", "ounce", "ounces")
	add("mass", 453.59237, "lb", "lbs", "pound", "pounds")
	add("mass", 6350.29318, "st", "stone", "stones")
	add("mass", 907184.74, "ton", "tons", "short ton")
	add("mass", 1e6, "tonne", "tonnes", "t", "metric ton")
	// volume, in milliliters (U.S. customary)
	add("volume", 1, "ml", "milliliter", "milliliters", "millilitre", "millilitres")
	add("volume", 1000, "l", "liter", "liters", "litre", "litres")
	add("volume", 4.92892159375, "tsp", "teaspoon", "teaspoons")
	add("volume", 14.78676478125, "tbsp", "tablespoon", "tablespoons")
	add("volume", 29.5735295625, "floz", "fl oz", "fluid ounce", "fluid ounces")
	add("volume", 236.5882365, "cup", "cups")
	add("volume", 473.176473, "pt", "pint", "pints")
	add("volume", 946.352946, "qt", "quart", "quarts")
	add("volume", 3785.411784, "gal", "gallon", "gallons")
	// speed, in meters per second
	add("speed", 1, "mps", "m/s")
	add("speed", 1/3.6, "kph", "km/h", "kmh")
	add("speed", 0.44704, "mph")
	add("speed", 1852.0/3600, "knot", "knots", "kn", "kt")
	// area, in square meters
	add("area", 1, "sqm", "m2", "m²", "square meter", "square meters")
	add("area", 0.09290304, "sqft", "ft2", "ft²", "square foot", "square feet")
	add("area", 4046.8564224, "acre", "acres")
	add("area", 10000, "hectare", "hectares", "ha")
	add("area", 2589988.110336, "sqmi", "mi2", "mi²", "square mile", "square miles")
	add("area", 1e6, "sqkm", "km2", "km²", "square kilometer", "square kilometers")
	// pressure, in pascals
	add("pressure", 1, "pa", "pascal", "pascals")
	add("pressure", 100, "hpa", "mbar", "millibar", "millibars")
	add("pressure", 1000, "kpa")
	add("pressure", 100000, "bar")
	add("pressure", 6894.757293168, "psi")
	add("pressure", 3386.389, "inhg")
	add("pressure", 133.322387415, "mmhg")
	add("pressure", 101325, "atm")
	// energy, in joules
	add("energy", 1, "j", "joule", "joules")
	add("energy", 1000, "kj", "kilojoule", "kilojoules")
	add("energy", 4.184, "cal", "calorie", "calories")
	add("energy", 4184, "kcal", "kilocalorie", "kilocalories", "food calorie", "food calories")
	add("energy", 3600, "wh")
	add("energy", 3.6e6, "kwh")
	add("energy", 1055.05585262, "btu")
	// power, in watts
	add("power", 1, "w", "watt", "watts")
	add("power", 1000, "kw", "kilowatt", "kilowatts")
	add("power", 745.69987158227, "hp", "horsepower")
	// data, in bytes
	add("data", 1, "b", "byte", "bytes")
	add("data", 1e3, "kb", "kilobyte", "kilobytes")
	add("data", 1e6, "mb", "megabyte", "megabytes")
	add("data", 1e9, "gb", "gigabyte", "gigabytes")
	add("data", 1e12, "tb", "terabyte", "terabytes")
	add("data", 1024, "kib")
	add("data", 1<<20, "mib")
	add("data", 1<<30, "gib")
	add("data", 1<<40, "tib")
	// time, in seconds
	add("time", 1, "s", "sec", "second", "seconds")
	add("time", 60, "min", "minute", "minutes")
	add("time", 3600, "h", "hr", "hour", "hours")
	add("time", 86400, "day", "days")
	add("time", 604800, "week", "weeks")
	add("time", 31557600, "year", "years", "yr")
	return m
}()

func tempUnit(u string) string {
	switch u {
	case "c", "°c", "celsius", "centigrade":
		return "c"
	case "f", "°f", "fahrenheit":
		return "f"
	case "k", "kelvin":
		return "k"
	}
	return ""
}

// ConvertUnits converts a value between two units of the same kind.
func ConvertUnits(v float64, from, to string) (float64, error) {
	f, t := strings.ToLower(strings.TrimSpace(from)), strings.ToLower(strings.TrimSpace(to))
	if a, b := tempUnit(f), tempUnit(t); a != "" || b != "" {
		if a == "" || b == "" {
			return 0, fmt.Errorf("can't convert %s to %s", from, to)
		}
		k := v
		switch a {
		case "c":
			k = v + 273.15
		case "f":
			k = (v-32)*5/9 + 273.15
		}
		switch b {
		case "c":
			return k - 273.15, nil
		case "f":
			return (k-273.15)*9/5 + 32, nil
		}
		return k, nil
	}
	a, ok := units[f]
	if !ok {
		return 0, fmt.Errorf("don't know the unit %q", from)
	}
	b, ok := units[t]
	if !ok {
		return 0, fmt.Errorf("don't know the unit %q", to)
	}
	if a.kind != b.kind {
		return 0, fmt.Errorf("can't convert %s (%s) to %s (%s)", from, a.kind, to, b.kind)
	}
	return v * a.factor / b.factor, nil
}
