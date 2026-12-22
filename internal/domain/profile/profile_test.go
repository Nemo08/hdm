package profile_test

import (
	"reflect"
	"testing"

	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// CRM URI базового профиля (DEV-006 §6.1, ADR-0001).
const (
	uriPerson = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")
	uriEvent  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")
)

// T1: содержимое Base() — ровно E21 Person и E5 Event, оба SupportReadOnly.
func TestBaseProfileContents(t *testing.T) {
	p := profile.Base()

	if got := p.GetLevel(uriPerson); got != profile.SupportReadOnly {
		t.Errorf("Base(): GetLevel(E21_Person) = %s, ожидался %s",
			got, profile.SupportReadOnly)
	}
	if got := p.GetLevel(uriEvent); got != profile.SupportReadOnly {
		t.Errorf("Base(): GetLevel(E5_Event) = %s, ожидался %s",
			got, profile.SupportReadOnly)
	}
	if !p.IsSupported(uriPerson) || !p.IsSupported(uriEvent) {
		t.Error("Base(): IsSupported должен быть true для E21_Person и E5_Event")
	}
}

// T2: классы без записей в профиле — SupportUnknown, IsSupported false.
func TestUnlistedClasses(t *testing.T) {
	p := profile.Base()

	unlisted := []semantic.URI{
		semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E53_Place"),
		semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E52_Time-Span"),
		semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation"),
		semantic.URI("urn:hdm:test:unknown-class"),
	}
	for _, uri := range unlisted {
		if got := p.GetLevel(uri); got != profile.SupportUnknown {
			t.Errorf("GetLevel(%s) = %s, ожидался %s", uri, got, profile.SupportUnknown)
		}
		if p.IsSupported(uri) {
			t.Errorf("IsSupported(%s) = true, ожидался false", uri)
		}
	}
}

// T3: нулевой Profile корректен: GetLevel — SupportUnknown, IsSupported — false.
func TestZeroProfile(t *testing.T) {
	var p profile.Profile

	for _, uri := range []semantic.URI{uriPerson, uriEvent, semantic.URI("urn:hdm:test:any")} {
		if got := p.GetLevel(uri); got != profile.SupportUnknown {
			t.Errorf("нулевой Profile: GetLevel(%s) = %s, ожидался %s",
				uri, got, profile.SupportUnknown)
		}
		if p.IsSupported(uri) {
			t.Errorf("нулевой Profile: IsSupported(%s) = true, ожидался false", uri)
		}
	}
}

// T4: нулевое значение и строковое представление SupportLevel.
func TestSupportLevelString(t *testing.T) {
	if profile.SupportLevel(0) != profile.SupportUnknown {
		t.Error("SupportLevel(0) должен равняться SupportUnknown")
	}

	levels := []profile.SupportLevel{
		profile.SupportUnknown,
		profile.SupportOpaque,
		profile.SupportReadOnly,
		profile.SupportPartial,
		profile.SupportFull,
	}
	seen := make(map[string]profile.SupportLevel, len(levels))
	for _, l := range levels {
		s := l.String()
		if s == "" {
			t.Errorf("String() уровня %d: пустая строка", int(l))
		}
		if prev, dup := seen[s]; dup {
			t.Errorf("String() уровня %d и уровня %d совпадают: %q", int(prev), int(l), s)
		}
		seen[s] = l
	}

	for _, tc := range []struct {
		level profile.SupportLevel
		want  string
	}{
		{profile.SupportLevel(42), "SupportLevel(42)"},
		{profile.SupportLevel(-1), "SupportLevel(-1)"},
		{profile.SupportLevel(int(profile.SupportFull) + 1), "SupportLevel(5)"},
	} {
		if got := tc.level.String(); got != tc.want {
			t.Errorf("String() для некорректного числа = %q, ожидалось %q", got, tc.want)
		}
	}
}

// T5: лестница уровней через New(): GetLevel возвращает записанные уровни;
// IsSupported — false для Opaque, true для ReadOnly/Partial/Full.
func TestLevelLadderViaNew(t *testing.T) {
	p, err := profile.New(
		profile.Entry{ClassURI: semantic.URI("urn:hdm:test:opaque"), Level: profile.SupportOpaque},
		profile.Entry{ClassURI: semantic.URI("urn:hdm:test:readonly"), Level: profile.SupportReadOnly},
		profile.Entry{ClassURI: semantic.URI("urn:hdm:test:partial"), Level: profile.SupportPartial},
		profile.Entry{ClassURI: semantic.URI("urn:hdm:test:full"), Level: profile.SupportFull},
	)
	if err != nil {
		t.Fatalf("New() с корректными записями вернул ошибку: %v", err)
	}

	wantLevels := map[semantic.URI]profile.SupportLevel{
		semantic.URI("urn:hdm:test:opaque"):   profile.SupportOpaque,
		semantic.URI("urn:hdm:test:readonly"): profile.SupportReadOnly,
		semantic.URI("urn:hdm:test:partial"):  profile.SupportPartial,
		semantic.URI("urn:hdm:test:full"):     profile.SupportFull,
	}
	for uri, want := range wantLevels {
		if got := p.GetLevel(uri); got != want {
			t.Errorf("GetLevel(%s) = %s, ожидался %s", uri, got, want)
		}
	}

	wantSupported := map[semantic.URI]bool{
		semantic.URI("urn:hdm:test:opaque"):   false,
		semantic.URI("urn:hdm:test:readonly"): true,
		semantic.URI("urn:hdm:test:partial"):  true,
		semantic.URI("urn:hdm:test:full"):     true,
	}
	for uri, want := range wantSupported {
		if got := p.IsSupported(uri); got != want {
			t.Errorf("IsSupported(%s) = %v, ожидалось %v", uri, got, want)
		}
	}
}

// T6: New() отвергает некорректные записи; при ошибке — нулевой Profile.
func TestNewRejectsInvalidEntries(t *testing.T) {
	const validURI = semantic.URI("urn:hdm:test:class")

	tests := []struct {
		name  string
		entry profile.Entry
	}{
		{"пустой ClassURI", profile.Entry{ClassURI: "", Level: profile.SupportReadOnly}},
		{"отрицательный уровень", profile.Entry{ClassURI: validURI, Level: profile.SupportLevel(-1)}},
		{"уровень за пределами шкалы", profile.Entry{ClassURI: validURI, Level: profile.SupportLevel(5)}},
		{"явный SupportUnknown", profile.Entry{ClassURI: validURI, Level: profile.SupportUnknown}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := profile.New(tc.entry)
			if err == nil {
				t.Fatalf("New(%+v) не вернул ошибку", tc.entry)
			}
			if !reflect.DeepEqual(p, profile.Profile{}) {
				t.Errorf("New(%+v) при ошибке вернул ненулевой Profile: %+v", tc.entry, p)
			}
			if got := p.GetLevel(validURI); got != profile.SupportUnknown {
				t.Errorf("New(%+v) при ошибке вернул Profile с уровнем %s для %s",
					tc.entry, got, validURI)
			}
		})
	}
}

// T7: New() отвергает дублирующийся ClassURI; при ошибке — нулевой Profile.
func TestNewRejectsDuplicateClassURI(t *testing.T) {
	const uri = semantic.URI("urn:hdm:test:dup")

	p, err := profile.New(
		profile.Entry{ClassURI: uri, Level: profile.SupportReadOnly},
		profile.Entry{ClassURI: uri, Level: profile.SupportFull},
	)
	if err == nil {
		t.Fatal("New() с дублирующимся ClassURI не вернул ошибку")
	}
	if !reflect.DeepEqual(p, profile.Profile{}) {
		t.Errorf("New() при ошибке вернул ненулевой Profile: %+v", p)
	}
}

// T8: неизменяемость: изменение входного среза не влияет на профиль;
// повторные вызовы Base() независимы.
func TestProfileImmutability(t *testing.T) {
	const uri = semantic.URI("urn:hdm:test:immutable")

	entries := []profile.Entry{
		{ClassURI: uri, Level: profile.SupportReadOnly},
	}
	p, err := profile.New(entries...)
	if err != nil {
		t.Fatalf("New() вернул ошибку: %v", err)
	}

	entries[0].Level = profile.SupportFull
	entries[0].ClassURI = semantic.URI("urn:hdm:test:other")

	if got := p.GetLevel(uri); got != profile.SupportReadOnly {
		t.Errorf("после изменения входного среза GetLevel(%s) = %s, ожидался %s",
			uri, got, profile.SupportReadOnly)
	}
	if p.IsSupported(semantic.URI("urn:hdm:test:other")) {
		t.Error("профиль не должен содержать ClassURI из изменённого входного среза")
	}

	for i := range 3 {
		b := profile.Base()
		if got := b.GetLevel(uriPerson); got != profile.SupportReadOnly {
			t.Errorf("Base() вызов %d: GetLevel(E21_Person) = %s, ожидался %s",
				i+1, got, profile.SupportReadOnly)
		}
		if got := b.GetLevel(uriEvent); got != profile.SupportReadOnly {
			t.Errorf("Base() вызов %d: GetLevel(E5_Event) = %s, ожидался %s",
				i+1, got, profile.SupportReadOnly)
		}
	}
}
