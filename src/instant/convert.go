package instant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ConvertHandler handles unit conversions
type ConvertHandler struct {
	patterns    []*regexp.Regexp
	barePattern *regexp.Regexp
}

// NewConvertHandler creates a new conversion handler
func NewConvertHandler() *ConvertHandler {
	return &ConvertHandler{
		patterns: []*regexp.Regexp{
			// "convert X unit to unit" or "X unit to unit" or "X unit in unit"
			regexp.MustCompile(`(?i)^(?:convert\s+)?(\d+(?:\.\d+)?)\s*([a-zA-Z°/]+(?:\s+[a-zA-Z]+){0,2})\s+(?:to|in|->)\s+([a-zA-Z°/]+(?:\s+[a-zA-Z]+){0,2})$`),
			// "X unit = ? unit"
			regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*([a-zA-Z°/]+(?:\s+[a-zA-Z]+){0,2})\s*=\s*\?\s*([a-zA-Z°/]+(?:\s+[a-zA-Z]+){0,2})$`),
		},
		// "convert X unit" or bare "X unit" with no destination given (e.g.
		// "convert 33 degrees", "22 meters"). The target unit is resolved
		// from the global unit-system default (see UnitsFromContext).
		barePattern: regexp.MustCompile(`(?i)^(?:convert\s+)?(\d+(?:\.\d+)?)\s*(degrees?|°|[a-zA-Z/]+(?:\s+[a-zA-Z]+){0,2})$`),
	}
}

func (h *ConvertHandler) Name() string {
	return "convert"
}

func (h *ConvertHandler) Patterns() []*regexp.Regexp {
	return append(append([]*regexp.Regexp{}, h.patterns...), h.barePattern)
}

func (h *ConvertHandler) CanHandle(query string) bool {
	for _, p := range h.patterns {
		if p.MatchString(query) {
			return true
		}
	}
	if matches := h.barePattern.FindStringSubmatch(query); len(matches) == 3 {
		_, _, ok := unitSystem(normalizeUnit(strings.ToLower(matches[2])))
		return ok || isAmbiguousTemperatureUnit(matches[2])
	}
	return false
}

func (h *ConvertHandler) HandleInstantQuery(ctx context.Context, query string) (*Answer, error) {
	var value float64
	var fromUnit, toUnit string

	for _, p := range h.patterns {
		if matches := p.FindStringSubmatch(query); len(matches) == 4 {
			value, _ = strconv.ParseFloat(matches[1], 64)
			fromUnit = strings.ToLower(matches[2])
			toUnit = strings.ToLower(matches[3])
			break
		}
	}

	if fromUnit == "" || toUnit == "" {
		return h.handleBareUnit(ctx, query)
	}

	// Normalize unit names
	fromUnit = normalizeUnit(fromUnit)
	toUnit = normalizeUnit(toUnit)

	// Perform conversion
	result, err := convert(value, fromUnit, toUnit)
	if err != nil {
		return &Answer{
			Type:    AnswerTypeConvert,
			Query:   query,
			Title:   "Unit Conversion",
			Content: fmt.Sprintf("Cannot convert %s to %s: %v", fromUnit, toUnit, err),
		}, nil
	}

	return &Answer{
		Type:  AnswerTypeConvert,
		Query: query,
		Title: "Unit Conversion",
		Content: fmt.Sprintf("<div class=\"conversion-result\">%s %s = <strong class=\"instant-answer-emphasis\">%s %s</strong></div>",
			formatNumber(value), fromUnit, formatNumber(result), toUnit),
		Data: map[string]interface{}{
			"value":    value,
			"fromUnit": fromUnit,
			"toUnit":   toUnit,
			"result":   result,
		},
	}, nil
}

// unitSystemPair holds the representative unit for each unit system within
// a conversion category.
type unitSystemPair struct {
	metric   string
	imperial string
}

// categorySystems maps each unit-system-aware category to its representative
// metric and imperial units, used to resolve a target unit when a query
// doesn't specify one explicitly.
var categorySystems = map[string]unitSystemPair{
	"temperature": {metric: "celsius", imperial: "fahrenheit"},
	"length":      {metric: "meters", imperial: "feet"},
	"weight":      {metric: "kilograms", imperial: "pounds"},
	"volume":      {metric: "liters", imperial: "gallons"},
	"area":        {metric: "square meters", imperial: "square feet"},
	"speed":       {metric: "kilometers per hour", imperial: "miles per hour"},
}

// unitCategoryAndSystem maps every normalized unit that belongs to a
// metric/imperial pair to its category and system.
var unitCategoryAndSystem = map[string]struct{ category, system string }{
	"celsius":             {"temperature", "metric"},
	"fahrenheit":          {"temperature", "imperial"},
	"meters":              {"length", "metric"},
	"kilometers":          {"length", "metric"},
	"centimeters":         {"length", "metric"},
	"millimeters":         {"length", "metric"},
	"miles":               {"length", "imperial"},
	"feet":                {"length", "imperial"},
	"inches":              {"length", "imperial"},
	"yards":               {"length", "imperial"},
	"grams":               {"weight", "metric"},
	"kilograms":           {"weight", "metric"},
	"milligrams":          {"weight", "metric"},
	"tonnes":              {"weight", "metric"},
	"pounds":              {"weight", "imperial"},
	"ounces":              {"weight", "imperial"},
	"tons":                {"weight", "imperial"},
	"stones":              {"weight", "imperial"},
	"liters":              {"volume", "metric"},
	"milliliters":         {"volume", "metric"},
	"gallons":             {"volume", "imperial"},
	"quarts":              {"volume", "imperial"},
	"pints":               {"volume", "imperial"},
	"cups":                {"volume", "imperial"},
	"square meters":       {"area", "metric"},
	"hectares":            {"area", "metric"},
	"square feet":         {"area", "imperial"},
	"acres":               {"area", "imperial"},
	"kilometers per hour": {"speed", "metric"},
	"meters per second":   {"speed", "metric"},
	"miles per hour":      {"speed", "imperial"},
	"knots":               {"speed", "imperial"},
}

// unitSystem returns the category and unit system ("metric" or "imperial")
// for a normalized unit, e.g. unitSystem("meters") -> ("length", "metric").
func unitSystem(normalizedUnit string) (category, system string, ok bool) {
	if v, found := unitCategoryAndSystem[normalizedUnit]; found {
		return v.category, v.system, true
	}
	return "", "", false
}

// isAmbiguousTemperatureUnit reports whether the raw unit token is a
// system-less temperature marker (e.g. "degree", "degrees", "°") that
// requires the global unit-system default to resolve.
func isAmbiguousTemperatureUnit(rawUnit string) bool {
	switch strings.ToLower(rawUnit) {
	case "degree", "degrees", "°":
		return true
	default:
		return false
	}
}

// oppositeSystem returns "metric" for "imperial" and vice versa.
func oppositeSystem(system string) string {
	if system == "metric" {
		return "imperial"
	}
	return "metric"
}

// handleBareUnit handles a query that gives a value and a unit but no
// explicit target (e.g. "convert 33 degrees", "22 meters"). The source
// system is resolved from the unit itself; ambiguous temperature markers
// ("degrees") are assumed to be in the system opposite the global default.
// The result is always expressed in the global default's system. If the
// source is already in the global system there is nothing useful to
// auto-convert, so the query is left for normal search handling.
func (h *ConvertHandler) handleBareUnit(ctx context.Context, query string) (*Answer, error) {
	matches := h.barePattern.FindStringSubmatch(query)
	if len(matches) != 3 {
		return nil, nil
	}

	value, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return nil, nil
	}
	rawUnit := matches[2]

	global := UnitsFromContext(ctx)

	var category, fromUnit string
	if isAmbiguousTemperatureUnit(rawUnit) {
		category = "temperature"
		fromUnit = categorySystemsUnit(categorySystems[category], oppositeSystem(global))
	} else {
		normalized := normalizeUnit(strings.ToLower(rawUnit))
		cat, system, ok := unitSystem(normalized)
		if !ok {
			return nil, nil
		}
		if system == global {
			// Already in the global system - nothing to auto-convert to.
			return nil, nil
		}
		category = cat
		fromUnit = normalized
	}

	toUnit := categorySystemsUnit(categorySystems[category], global)

	result, err := convert(value, fromUnit, toUnit)
	if err != nil {
		return nil, nil
	}

	return &Answer{
		Type:  AnswerTypeConvert,
		Query: query,
		Title: "Unit Conversion",
		Content: fmt.Sprintf("<div class=\"conversion-result\">%s %s = <strong class=\"instant-answer-emphasis\">%s %s</strong></div>",
			formatNumber(value), fromUnit, formatNumber(result), toUnit),
		Data: map[string]interface{}{
			"value":    value,
			"fromUnit": fromUnit,
			"toUnit":   toUnit,
			"result":   result,
			"global":   global,
		},
	}, nil
}

func categorySystemsUnit(pair unitSystemPair, system string) string {
	if system == "imperial" {
		return pair.imperial
	}
	return pair.metric
}

// normalizeUnit normalizes unit names to standard form
func normalizeUnit(unit string) string {
	unit = strings.Join(strings.Fields(strings.ToLower(unit)), " ")
	aliases := map[string]string{
		// Length
		"m":           "meters",
		"meter":       "meters",
		"metre":       "meters",
		"metres":      "meters",
		"km":          "kilometers",
		"kilometer":   "kilometers",
		"kilometre":   "kilometers",
		"kilometres":  "kilometers",
		"cm":          "centimeters",
		"centimeter":  "centimeters",
		"centimetre":  "centimeters",
		"centimetres": "centimeters",
		"mm":          "millimeters",
		"millimeter":  "millimeters",
		"millimetre":  "millimeters",
		"millimetres": "millimeters",
		"mi":          "miles",
		"mile":        "miles",
		"ft":          "feet",
		"foot":        "feet",
		"in":          "inches",
		"inch":        "inches",
		"yd":          "yards",
		"yard":        "yards",

		// Weight/Mass
		"kg":        "kilograms",
		"kilogram":  "kilograms",
		"g":         "grams",
		"gram":      "grams",
		"mg":        "milligrams",
		"milligram": "milligrams",
		"lb":        "pounds",
		"lbs":       "pounds",
		"pound":     "pounds",
		"oz":        "ounces",
		"ounce":     "ounces",
		"t":         "tons",
		"ton":       "tons",
		"st":        "stones",
		"stone":     "stones",
		"tonne":     "tonnes",

		// Temperature
		"c":  "celsius",
		"°c": "celsius",
		"f":  "fahrenheit",
		"°f": "fahrenheit",
		"k":  "kelvin",
		"°k": "kelvin",

		// Volume
		"l":          "liters",
		"liter":      "liters",
		"litre":      "liters",
		"litres":     "liters",
		"ml":         "milliliters",
		"milliliter": "milliliters",
		"millilitre": "milliliters",
		"gal":        "gallons",
		"gallon":     "gallons",
		"qt":         "quarts",
		"quart":      "quarts",
		"pt":         "pints",
		"pint":       "pints",
		"cup":        "cups",
		"tsp":        "teaspoons", "teaspoon": "teaspoons", "teaspoons": "teaspoons",
		"tbsp": "tablespoons", "tablespoon": "tablespoons", "tablespoons": "tablespoons",

		// Area
		"sq m": "square meters", "sqm": "square meters", "square meter": "square meters", "square meters": "square meters", "square metre": "square meters", "square metres": "square meters",
		"sq ft": "square feet", "sqft": "square feet", "square foot": "square feet", "square feet": "square feet",
		"acre": "acres", "acres": "acres", "ha": "hectares", "hectare": "hectares", "hectares": "hectares",

		// Speed
		"mph": "miles per hour", "mi/h": "miles per hour", "miles per hour": "miles per hour",
		"km/h": "kilometers per hour", "kph": "kilometers per hour", "kilometers per hour": "kilometers per hour", "kilometres per hour": "kilometers per hour",
		"m/s": "meters per second", "meters per second": "meters per second", "metres per second": "meters per second",
		"knot": "knots", "knots": "knots",
		"degree": "degrees", "degrees": "degrees", "deg": "degrees", "°": "degrees",
		"radian": "radians", "radians": "radians", "rad": "radians",

		// Time
		"s":      "seconds",
		"sec":    "seconds",
		"second": "seconds",
		"min":    "minutes",
		"minute": "minutes",
		"h":      "hours",
		"hr":     "hours",
		"hour":   "hours",
		"d":      "days",
		"day":    "days",
		"wk":     "weeks",
		"week":   "weeks",
		"mo":     "months",
		"month":  "months",
		"yr":     "years",
		"year":   "years",

		// Data
		"b":        "bytes",
		"byte":     "bytes",
		"kb":       "kilobytes",
		"kilobyte": "kilobytes",
		"mb":       "megabytes",
		"megabyte": "megabytes",
		"gb":       "gigabytes",
		"gigabyte": "gigabytes",
		"tb":       "terabytes",
		"terabyte": "terabytes",
	}

	if normalized, ok := aliases[unit]; ok {
		return normalized
	}
	return unit
}

// convert performs unit conversion
func convert(value float64, from, to string) (float64, error) {
	// Check if same unit
	if from == to {
		return value, nil
	}

	// Convert to base unit first, then to target
	// Length (base: meters)
	lengthToMeters := map[string]float64{
		"meters":      1,
		"kilometers":  1000,
		"centimeters": 0.01,
		"millimeters": 0.001,
		"miles":       1609.344,
		"feet":        0.3048,
		"inches":      0.0254,
		"yards":       0.9144,
	}

	// Weight (base: grams)
	weightToGrams := map[string]float64{
		"grams":      1,
		"kilograms":  1000,
		"milligrams": 0.001,
		"pounds":     453.592,
		"ounces":     28.3495,
		"tons":       907185,
		"stones":     6350.288,
		"tonnes":     1000000,
	}

	// Volume (base: liters)
	volumeToLiters := map[string]float64{
		"liters":      1,
		"milliliters": 0.001,
		"gallons":     3.78541,
		"quarts":      0.946353,
		"pints":       0.473176,
		"cups":        0.236588,
		"teaspoons":   0.00492892159375,
		"tablespoons": 0.01478676478125,
	}

	areaToSquareMeters := map[string]float64{
		"square meters": 1, "square feet": 0.09290304, "acres": 4046.8564224, "hectares": 10000,
	}

	speedToMetersPerSecond := map[string]float64{
		"meters per second": 1, "kilometers per hour": 1.0 / 3.6, "miles per hour": 0.44704, "knots": 0.5144444444444445,
	}

	angleToRadians := map[string]float64{"degrees": 0.017453292519943295, "radians": 1}

	// Time (base: seconds)
	timeToSeconds := map[string]float64{
		"seconds": 1,
		"minutes": 60,
		"hours":   3600,
		"days":    86400,
		"weeks":   604800,
		// average
		"months": 2629746,
		"years":  31556952,
	}

	// Data (base: bytes)
	dataToBytes := map[string]float64{
		"bytes":     1,
		"kilobytes": 1024,
		"megabytes": 1048576,
		"gigabytes": 1073741824,
		"terabytes": 1099511627776,
	}

	// Temperature (special handling)
	if (from == "celsius" || from == "fahrenheit" || from == "kelvin") &&
		(to == "celsius" || to == "fahrenheit" || to == "kelvin") {
		return convertTemperature(value, from, to), nil
	}

	// Try each conversion table
	tables := []map[string]float64{lengthToMeters, weightToGrams, volumeToLiters, areaToSquareMeters, speedToMetersPerSecond, angleToRadians, timeToSeconds, dataToBytes}

	for _, table := range tables {
		fromFactor, fromOk := table[from]
		toFactor, toOk := table[to]
		if fromOk && toOk {
			// Convert: value * fromFactor / toFactor
			return value * fromFactor / toFactor, nil
		}
	}

	return 0, fmt.Errorf("unknown conversion")
}

// convertTemperature handles temperature conversions
func convertTemperature(value float64, from, to string) float64 {
	// Convert to Celsius first
	var celsius float64
	switch from {
	case "celsius":
		celsius = value
	case "fahrenheit":
		celsius = (value - 32) * 5 / 9
	case "kelvin":
		celsius = value - 273.15
	default:
		// Unknown from unit, return original value
		return value
	}

	// Convert from Celsius to target
	switch to {
	case "celsius":
		return celsius
	case "fahrenheit":
		return celsius*9/5 + 32
	case "kelvin":
		return celsius + 273.15
	default:
		// Unknown to unit, return original value
		return value
	}
}
