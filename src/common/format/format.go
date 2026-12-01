package format

import (
	"fmt"
	"math"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// UnitTranslator returns a localized unit phrase for a unit key and count.
type UnitTranslator func(key string, count int) string

// Duration formats a duration with at most two largest fitting units.
func Duration(value time.Duration, lang string, translate UnitTranslator) string {
	if translate == nil {
		translate = englishUnit
	}
	negative := value < 0
	if negative {
		value = -value
	}
	seconds := int64(value / time.Second)
	units := []struct {
		key   string
		value int64
	}{
		{"seconds", seconds % 60},
		{"minutes", seconds / 60 % 60},
		{"hours", seconds / 3600 % 24},
		{"days", seconds / 86400},
	}
	var parts []string
	for index := len(units) - 1; index >= 0 && len(parts) < 2; index-- {
		if units[index].value == 0 && len(parts) > 0 {
			continue
		}
		if units[index].value > 0 || (seconds == 0 && index == 0) {
			count := int(units[index].value)
			parts = append(parts, fmt.Sprintf("%s %s", Count(int64(count), lang), translate("plurals.duration."+units[index].key, count)))
		}
	}
	result := strings.Join(parts, " ")
	if negative {
		return "-" + result
	}
	return result
}

// Size formats bytes using binary boundaries and at most one decimal place.
func Size(value uint64, lang string, translate UnitTranslator) string {
	if translate == nil {
		translate = englishUnit
	}
	units := []string{"bytes", "kilobytes", "megabytes", "gigabytes", "terabytes"}
	amount := float64(value)
	unit := 0
	for amount >= 1024 && unit < len(units)-1 {
		amount /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%s %s", Count(int64(value), lang), translate("plurals.size.bytes", int(value)))
	}
	amount = math.Round(amount*10) / 10
	count := 2
	if amount == 1 {
		count = 1
	}
	localizedAmount := Count(int64(amount), lang)
	if amount != float64(int64(amount)) {
		tag, err := language.Parse(lang)
		if err != nil {
			tag = language.English
		}
		localizedAmount = message.NewPrinter(tag).Sprintf("%.1f", amount)
	}
	return fmt.Sprintf("%s %s", localizedAmount, translate("plurals.size."+units[unit], count))
}

// Count formats an integer with locale-specific grouping and digits.
func Count(value int64, lang string) string {
	tag, err := language.Parse(lang)
	if err != nil {
		tag = language.English
	}
	return message.NewPrinter(tag).Sprintf("%d", value)
}

func englishUnit(key string, count int) string {
	unit := key[strings.LastIndexByte(key, '.')+1:]
	if count == 1 {
		return strings.TrimSuffix(unit, "s")
	}
	return unit
}
