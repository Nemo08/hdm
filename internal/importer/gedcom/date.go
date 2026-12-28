package gedcom

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Nemo08/hdm/internal/domain/layer"
)

var (
	calendarPrefix = regexp.MustCompile(`^@#([A-Za-z]+)@\s*`)
	monthNames     = map[string]int{
		"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
		"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
	}
	yearOnlyPattern  = regexp.MustCompile(`^(\d{1,9})$`)
	monthYearPattern = regexp.MustCompile(`^([A-Za-z]{3})\s+(\d{1,9})$`)
	fullDatePattern  = regexp.MustCompile(`^(\d{1,2})\s+([A-Za-z]{3})\s+(\d{1,9})$`)
	qualifierPattern = regexp.MustCompile(`(?i)^(ABT|EST|CAL|BEF|AFT|BET|FROM|TO)\s+(.+)$`)
)

type simpleDate struct {
	year  int
	month int
	day   int
	at    string
}

func (d simpleDate) ordinal() int64 {
	return int64(d.year)*10000 + int64(d.month)*100 + int64(d.day)
}

func stripCalendar(s string) (string, string, bool) {
	m := calendarPrefix.FindStringSubmatch(s)
	if m == nil {
		return "", s, true
	}
	switch strings.ToUpper(m[1]) {
	case "DGREGORIAN":
		return layer.CalendarGregorian, s[len(m[0]):], true
	case "DJULIAN":
		return layer.CalendarJulian, s[len(m[0]):], true
	default:
		return "", "", false
	}
}

func isLeap(astroYear int, cal string) bool {
	if cal == layer.CalendarJulian {
		return astroYear%4 == 0
	}
	return astroYear%4 == 0 && (astroYear%100 != 0 || astroYear%400 == 0)
}

func daysInMonth(year, month int, cal string) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		astro := year
		if astro < 0 {
			astro++
		}
		if isLeap(astro, cal) {
			return 29
		}
		return 28
	default:
		return 0
	}
}

func parseSimpleDate(body string, cal string) (simpleDate, bool) {
	s := strings.TrimSpace(body)
	if m := yearOnlyPattern.FindStringSubmatch(s); m != nil {
		year, _ := strconv.Atoi(m[1])
		if year == 0 {
			return simpleDate{}, false
		}
		return simpleDate{year: year, month: 1, day: 1, at: fmt.Sprintf("%04d", year)}, true
	}
	if m := monthYearPattern.FindStringSubmatch(s); m != nil {
		month := monthNames[strings.ToUpper(m[1])]
		year, _ := strconv.Atoi(m[2])
		if month == 0 || year == 0 {
			return simpleDate{}, false
		}
		return simpleDate{year: year, month: month, day: 1, at: fmt.Sprintf("%04d-%02d", year, month)}, true
	}
	if m := fullDatePattern.FindStringSubmatch(s); m != nil {
		day, _ := strconv.Atoi(m[1])
		month := monthNames[strings.ToUpper(m[2])]
		year, _ := strconv.Atoi(m[3])
		if month == 0 || year == 0 || day < 1 || day > daysInMonth(year, month, cal) {
			return simpleDate{}, false
		}
		return simpleDate{
			year: year, month: month, day: day,
			at: fmt.Sprintf("%04d-%02d-%02d", year, month, day),
		}, true
	}
	return simpleDate{}, false
}

func splitKeyword(body, separator string) (string, string, bool) {
	idx := strings.Index(strings.ToUpper(body), separator)
	if idx < 0 {
		return "", "", false
	}
	return strings.TrimSpace(body[:idx]), strings.TrimSpace(body[idx+len(separator):]), true
}

// ParseDate разбирает базовые даты GEDCOM в layer.TimeValue.
// Исходная строка всегда сохраняется в Raw; при нераспознанной дате
// второй результат равен false.
func ParseDate(raw string) (layer.TimeValue, bool) {
	trimmed := strings.TrimSpace(raw)
	cal, body, ok := stripCalendar(trimmed)
	if !ok {
		return layer.TimeValue{}, false
	}
	tv := layer.TimeValue{Raw: raw, Cal: cal}
	m := qualifierPattern.FindStringSubmatch(body)
	if m == nil {
		d, ok := parseSimpleDate(body, cal)
		if !ok {
			return layer.TimeValue{}, false
		}
		tv.Kind = layer.TimeInstant
		tv.From = &layer.Bound{At: d.at, Op: layer.OpEq}
		return tv, true
	}
	return parseQualifiedDate(&tv, strings.ToUpper(m[1]), m[2], cal)
}

func parseQualifiedDate(tv *layer.TimeValue, qualifier, body, cal string) (layer.TimeValue, bool) {
	switch qualifier {
	case "ABT", "EST", "CAL":
		d, ok := parseSimpleDate(body, cal)
		if !ok {
			return layer.TimeValue{}, false
		}
		tv.Kind, tv.From = layer.TimeInstant, &layer.Bound{At: d.at, Op: layer.OpApprox}
	case "BEF":
		d, ok := parseSimpleDate(body, cal)
		if !ok {
			return layer.TimeValue{}, false
		}
		tv.Kind, tv.To = layer.TimeInterval, &layer.Bound{At: d.at, Op: layer.OpLt}
	case "AFT":
		d, ok := parseSimpleDate(body, cal)
		if !ok {
			return layer.TimeValue{}, false
		}
		tv.Kind, tv.From = layer.TimeInterval, &layer.Bound{At: d.at, Op: layer.OpGt}
	case "BET", "FROM":
		return parseTwoBoundDate(tv, qualifier, body, cal)
	case "TO":
		d, ok := parseSimpleDate(body, cal)
		if !ok {
			return layer.TimeValue{}, false
		}
		tv.Kind, tv.To = layer.TimeInterval, &layer.Bound{At: d.at, Op: layer.OpLte}
	default:
		return layer.TimeValue{}, false
	}
	return *tv, true
}

func parseTwoBoundDate(tv *layer.TimeValue, qualifier, body, cal string) (layer.TimeValue, bool) {
	sep := " AND "
	if qualifier == "FROM" {
		sep = " TO "
	}
	firstText, secondText, found := splitKeyword(body, sep)
	if found {
		first, ok1 := parseSimpleDate(firstText, cal)
		second, ok2 := parseSimpleDate(secondText, cal)
		if !ok1 || !ok2 || first.ordinal() > second.ordinal() {
			return layer.TimeValue{}, false
		}
		tv.Kind = layer.TimeInterval
		if qualifier == "BET" {
			tv.Kind = layer.TimeInstant
		}
		tv.From = &layer.Bound{At: first.at, Op: layer.OpGte}
		tv.To = &layer.Bound{At: second.at, Op: layer.OpLte}
		return *tv, true
	}
	if qualifier != "FROM" {
		return layer.TimeValue{}, false
	}
	first, ok := parseSimpleDate(body, cal)
	if !ok {
		return layer.TimeValue{}, false
	}
	tv.Kind = layer.TimeInterval
	tv.From = &layer.Bound{At: first.at, Op: layer.OpGte}
	return *tv, true
}
