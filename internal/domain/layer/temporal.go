package layer

import (
	"regexp"
	"slices"
	"strconv"
)

// boundAtPattern разбирает строку Bound.at: знак, год из 4..9 цифр,
// опционально месяц и день из двух цифр.
var boundAtPattern = regexp.MustCompile(`^(-?)(\d{4,9})(?:-(\d{2}))?(?:-(\d{2}))?$`)

var validOps = []string{OpEq, OpApprox, OpGt, OpGte, OpLt, OpLte}

// chronoDate — дата в астрономической нумерации лет (исторический -0044
// соответствует астрономическому -43, года 0 не существует).
// jdn — юлианский день, обеспечивающий сравнение дат в G и J.
type chronoDate struct {
	year  int
	month int
	day   int
	jdn   int64
}

func (d chronoDate) compare(other chronoDate) int {
	switch {
	case d.jdn < other.jdn:
		return -1
	case d.jdn > other.jdn:
		return 1
	default:
		return 0
	}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func isLeapYear(astroYear int, calendar string) bool {
	if calendar == CalendarJulian {
		return astroYear%4 == 0
	}
	return astroYear%4 == 0 && (astroYear%100 != 0 || astroYear%400 == 0)
}

func daysInMonth(astroYear, month int, calendar string) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if isLeapYear(astroYear, calendar) {
			return 29
		}
		return 28
	default:
		return 0
	}
}

func julianDayNumber(astroYear, month, day int, calendar string) int64 {
	a := floorDiv(int64(14-month), 12)
	y := int64(astroYear+4800) - a
	m := int64(month) + 12*a - 3
	if calendar == CalendarGregorian {
		return int64(day) + (153*m+2)/5 + 365*y + floorDiv(y, 4) - floorDiv(y, 100) + floorDiv(y, 400) - 32045
	}
	return int64(day) + (153*m+2)/5 + 365*y + floorDiv(y, 4) - 32083
}

func resolveCalendar(cal, defaultCalendar string) string {
	if cal != "" {
		return cal
	}
	if defaultCalendar != "" {
		return defaultCalendar
	}
	return DefaultCalendar
}

func knownCalendar(cal string) bool {
	return cal == CalendarGregorian || cal == CalendarJulian
}

func historicalToAstro(year int) int {
	if year < 0 {
		return year + 1
	}
	return year
}

func validateCalendarDate(year, month, day int, calendar, at string) error {
	if !knownCalendar(calendar) {
		return nil
	}
	if month != 0 && (month < 1 || month > 12) {
		return wrapErr(ErrInvalidBound, "месяц вне 01..12 в at: "+at)
	}
	if day != 0 && (day < 1 || day > daysInMonth(historicalToAstro(year), month, calendar)) {
		return wrapErr(ErrInvalidBound, "некорректный день для календаря "+calendar+" в at: "+at)
	}
	return nil
}

func parseBoundAt(at, calendar string) (chronoDate, error) {
	match := boundAtPattern.FindStringSubmatch(at)
	if match == nil {
		return chronoDate{}, wrapErr(ErrInvalidBound, "некорректный формат at: "+at)
	}
	year, err := strconv.Atoi(match[2])
	if err != nil {
		return chronoDate{}, wrapErr(ErrInvalidBound, "некорректный год в at: "+at)
	}
	if match[1] == "-" {
		year = -year
	}
	if year == 0 {
		return chronoDate{}, wrapErr(ErrInvalidBound, "год 0 запрещён в at: "+at)
	}
	month, day := 0, 0
	if match[3] != "" {
		month, _ = strconv.Atoi(match[3])
	}
	if match[4] != "" {
		day, _ = strconv.Atoi(match[4])
	}
	if err := validateCalendarDate(year, month, day, calendar, at); err != nil {
		return chronoDate{}, err
	}
	compMonth, compDay := month, day
	if compMonth == 0 {
		compMonth = 1
	}
	if compDay == 0 {
		compDay = 1
	}
	return chronoDate{
		year:  year,
		month: month,
		day:   day,
		jdn:   julianDayNumber(historicalToAstro(year), compMonth, compDay, calendar),
	}, nil
}

func validateBound(b *Bound, calendar string) (chronoDate, error) {
	if b == nil {
		return chronoDate{}, wrapErr(ErrInvalidBound, "отсутствует Bound")
	}
	if !slices.Contains(validOps, b.Op) {
		return chronoDate{}, wrapErr(ErrInvalidBound, "недопустимый оператор op: "+b.Op)
	}
	return parseBoundAt(b.At, calendar)
}

func validateTimeValue(tv *TimeValue, defaultCalendar string) ([]error, []error) {
	calendar := resolveCalendar(tv.Cal, defaultCalendar)
	var errs, warns []error
	if tv.Kind != TimeInstant && tv.Kind != TimeInterval {
		errs = append(errs, wrapErr(ErrInvalidTime, "недопустимый kind: "+tv.Kind))
	}
	fromDate, err := validateBound(tv.From, calendar)
	if tv.From != nil && err != nil {
		errs = append(errs, err)
	}
	toDate, err := validateBound(tv.To, calendar)
	if tv.To != nil && err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return errs, warns
	}
	errs = append(errs, validateTimeOps(tv)...)
	if !knownCalendar(calendar) && (tv.From != nil || tv.To != nil) {
		warns = append(warns, wrapErr(ErrIncompleteCheck, "календарь "+calendar+" непрозрачен, сравнение границ отключено"))
	}
	if tv.From != nil && tv.To != nil && knownCalendar(calendar) {
		errs = append(errs, validateNonEmpty(tv, fromDate, toDate)...)
	}
	return errs, warns
}

func validateInstantOps(tv *TimeValue) []error {
	if tv.From == nil {
		return []error{wrapErr(ErrInvalidTime, "instant требует границу from")}
	}
	if tv.To == nil {
		if !slices.Contains([]string{OpEq, OpApprox}, tv.From.Op) {
			return []error{wrapErr(ErrInvalidTime, "instant с 1 границей допускает только eq или approx")}
		}
		return nil
	}
	if !slices.Contains([]string{OpGt, OpGte}, tv.From.Op) ||
		!slices.Contains([]string{OpLt, OpLte}, tv.To.Op) {
		return []error{wrapErr(ErrInvalidTime, "instant с 2 границами требует from ∈ {gt, gte}, to ∈ {lt, lte}")}
	}
	return nil
}

func validateIntervalOps(tv *TimeValue) []error {
	var errs []error
	if tv.From == nil && tv.To == nil {
		errs = append(errs, wrapErr(ErrInvalidTime, "interval требует хотя бы одну границу"))
	}
	if tv.From != nil && !slices.Contains([]string{OpEq, OpApprox, OpGt, OpGte}, tv.From.Op) {
		errs = append(errs, wrapErr(ErrInvalidTime, "недопустимый from.op для interval: "+tv.From.Op))
	}
	if tv.To != nil && !slices.Contains([]string{OpEq, OpApprox, OpLt, OpLte}, tv.To.Op) {
		errs = append(errs, wrapErr(ErrInvalidTime, "недопустимый to.op для interval: "+tv.To.Op))
	}
	if tv.From != nil && tv.From.Op == OpApprox && tv.To == nil {
		errs = append(errs, wrapErr(ErrInvalidTime, "approx для from задаётся только при наличии обеих границ"))
	}
	if tv.To != nil && tv.To.Op == OpApprox && tv.From == nil {
		errs = append(errs, wrapErr(ErrInvalidTime, "approx для to задаётся только при наличии обеих границ"))
	}
	return errs
}

func validateTimeOps(tv *TimeValue) []error {
	switch tv.Kind {
	case TimeInstant:
		return validateInstantOps(tv)
	case TimeInterval:
		return validateIntervalOps(tv)
	default:
		return nil
	}
}

func validateNonEmpty(tv *TimeValue, fromDate, toDate chronoDate) []error {
	cmp := fromDate.compare(toDate)
	if cmp > 0 {
		return []error{wrapErr(ErrEmptyInterval, "from позже to")}
	}
	if cmp == 0 {
		fromOK := slices.Contains([]string{OpEq, OpApprox, OpGte}, tv.From.Op)
		toOK := slices.Contains([]string{OpEq, OpApprox, OpLte}, tv.To.Op)
		if !fromOK || !toOK {
			return []error{wrapErr(ErrEmptyInterval, "равные границы допускают from ∈ {eq, approx, gte} и to ∈ {eq, approx, lte}")}
		}
	}
	return nil
}

// temporalRange — интервал, извлечённый из TimeValue для проверки пересечения.
type temporalRange struct {
	complete       bool
	lower          chronoDate
	lowerInclusive bool
	upper          chronoDate
	upperInclusive bool
}

func timeValueRange(tv *TimeValue, defaultCalendar string) temporalRange {
	if tv == nil || !knownCalendar(resolveCalendar(tv.Cal, defaultCalendar)) {
		return temporalRange{}
	}
	calendar := resolveCalendar(tv.Cal, defaultCalendar)
	if tv.Kind == TimeInstant && tv.From != nil && tv.To == nil {
		date, err := parseBoundAt(tv.From.At, calendar)
		if err != nil {
			return temporalRange{}
		}
		return temporalRange{complete: true, lower: date, lowerInclusive: true, upper: date, upperInclusive: true}
	}
	if tv.From == nil || tv.To == nil {
		return temporalRange{}
	}
	lower, err := parseBoundAt(tv.From.At, calendar)
	if err != nil {
		return temporalRange{}
	}
	upper, err := parseBoundAt(tv.To.At, calendar)
	if err != nil {
		return temporalRange{}
	}
	return temporalRange{
		complete:       true,
		lower:          lower,
		lowerInclusive: slices.Contains([]string{OpEq, OpApprox, OpGte}, tv.From.Op),
		upper:          upper,
		upperInclusive: slices.Contains([]string{OpEq, OpApprox, OpLte}, tv.To.Op),
	}
}

func tightenBound(cur chronoDate, curInc bool, next chronoDate, nextInc, upper bool) (chronoDate, bool) {
	cmp := next.compare(cur)
	preferNext := cmp > 0
	if upper {
		preferNext = cmp < 0
	}
	if preferNext || (cmp == 0 && !nextInc) {
		return next, nextInc
	}
	if cmp == 0 && !curInc {
		return cur, false
	}
	return cur, curInc
}

// rangesAllOverlap возвращает true, если доказано существование общей точки
// всех интервалов; proven == false означает, что часть дат несопоставима
// или границы открыты.
func rangesAllOverlap(ranges []temporalRange) (overlap, proven bool) {
	if len(ranges) == 0 {
		return false, false
	}
	for _, r := range ranges {
		if !r.complete {
			return false, false
		}
	}
	maxLower, lowerInc := ranges[0].lower, ranges[0].lowerInclusive
	minUpper, upperInc := ranges[0].upper, ranges[0].upperInclusive
	for _, r := range ranges[1:] {
		maxLower, lowerInc = tightenBound(maxLower, lowerInc, r.lower, r.lowerInclusive, false)
		minUpper, upperInc = tightenBound(minUpper, upperInc, r.upper, r.upperInclusive, true)
	}
	cmp := maxLower.compare(minUpper)
	return cmp < 0 || (cmp == 0 && lowerInc && upperInc), true
}

func statusRank(status string) int {
	switch status {
	case "", StatusConfirmed:
		return 0
	case StatusHypothesis:
		return 1
	case StatusDisputed:
		return 2
	case StatusRejected:
		return 3
	default:
		return 4
	}
}

type claimedTime struct {
	meta ClaimMeta
	when *TimeValue
}

func primaryDate(tv *TimeValue, defaultCalendar string) (chronoDate, bool) {
	if tv == nil || tv.From == nil {
		return chronoDate{}, false
	}
	calendar := resolveCalendar(tv.Cal, defaultCalendar)
	if !knownCalendar(calendar) {
		return chronoDate{}, false
	}
	date, err := parseBoundAt(tv.From.At, calendar)
	if err != nil {
		return chronoDate{}, false
	}
	return date, true
}

func selectCurrent(items []claimedTime, defaultCalendar string) int {
	best := -1
	for i, item := range items {
		if best == -1 {
			best = i
			continue
		}
		rb, rc := statusRank(items[best].meta.Status), statusRank(item.meta.Status)
		if rb != rc {
			if rc < rb {
				best = i
			}
			continue
		}
		db, okb := primaryDate(items[best].when, defaultCalendar)
		dc, okc := primaryDate(item.when, defaultCalendar)
		if okb && okc && dc.compare(db) > 0 {
			best = i
		}
	}
	return best
}

func selectClaimed[T any](items []T, extract func(T) claimedTime, defaultCalendar string) int {
	claimed := make([]claimedTime, len(items))
	for i, item := range items {
		claimed[i] = extract(item)
	}
	return selectCurrent(claimed, defaultCalendar)
}

// SelectWhen возвращает индекс актуального элемента whens по правилу:
// confirmed > hypothesis > disputed > rejected, затем более поздний from.at,
// затем исходный индекс. Для пустого среза возвращает -1.
func SelectWhen(whens []When, defaultCalendar string) int {
	return selectClaimed(whens, func(w When) claimedTime {
		return claimedTime{meta: w.ClaimMeta, when: &w.Value}
	}, defaultCalendar)
}

// SelectGeom возвращает индекс актуального элемента geoms по тому же правилу.
func SelectGeom(geoms []Geom, defaultCalendar string) int {
	return selectClaimed(geoms, func(g Geom) claimedTime {
		return claimedTime{meta: g.ClaimMeta, when: g.When}
	}, defaultCalendar)
}

// SelectAltName возвращает индекс актуального элемента alt_names по тому же правилу.
func SelectAltName(altNames []AltName, defaultCalendar string) int {
	return selectClaimed(altNames, func(a AltName) claimedTime {
		return claimedTime{meta: a.ClaimMeta, when: a.When}
	}, defaultCalendar)
}
