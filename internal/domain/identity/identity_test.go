package identity_test

import (
	"strings"
	"testing"

	"github.com/gofrs/uuid/v5"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
)

func TestNewGeneratesValidUUIDv7(t *testing.T) {
	id, err := identity.New()
	if err != nil {
		t.Fatalf("New() вернул неожиданную ошибку: %v", err)
	}
	if id.IsZero() {
		t.Fatal("New() вернул нулевой идентификатор")
	}
	parsed, err := uuid.FromString(id.String())
	if err != nil {
		t.Fatalf("идентификатор не разбирается как UUID: %v", err)
	}
	if parsed.Version() != 7 {
		t.Fatalf("идентификатор не является UUIDv7: получена версия %d", parsed.Version())
	}
}

func TestNewGeneratesDistinctIdentifiers(t *testing.T) {
	const count = 100
	seen := make(map[identity.ID]struct{}, count)
	for i := 0; i < count; i++ {
		id, err := identity.New()
		if err != nil {
			t.Fatalf("вызов New() №%d вернул неожиданную ошибку: %v", i, err)
		}
		if _, duplicate := seen[id]; duplicate {
			t.Fatalf("New() вернул повторяющийся идентификатор: %s", id)
		}
		seen[id] = struct{}{}
	}
}

func TestParseRoundTrip(t *testing.T) {
	original, err := identity.New()
	if err != nil {
		t.Fatalf("New() вернул неожиданную ошибку: %v", err)
	}
	parsed, err := identity.Parse(original.String())
	if err != nil {
		t.Fatalf("Parse() не разобрал собственный идентификатор: %v", err)
	}
	if parsed != original {
		t.Fatalf("идентификатор не сохранился при сериализации и разборе: %s != %s", parsed, original)
	}
}

func TestParseRejectsInvalidStrings(t *testing.T) {
	invalid := []string{
		"",
		"not-a-uuid",
		"6ba7c828-ba78-11d3-8a39-0800200c9a66-extra",
		strings.Repeat("x", 36),
		"6ba7c828-ba78-11d3-8a39-0800200c9a6",
	}
	for _, s := range invalid {
		_, err := identity.Parse(s)
		if err == nil {
			t.Fatalf("Parse(%q) не вернул ошибку", s)
		}
		if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
			t.Fatalf("Parse(%q) вернул ошибку без кода %q: %v", s, domainerrors.CodeInvalid, err)
		}
	}
}

func TestParseRejectsNonV7Identifiers(t *testing.T) {
	v4, err := uuid.NewV4()
	if err != nil {
		t.Fatalf("генерация UUIDv4 для теста не удалась: %v", err)
	}
	_, err = identity.Parse(v4.String())
	if err == nil {
		t.Fatal("Parse() принял UUID не версии 7")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("Parse() вернул ошибку без кода %q: %v", domainerrors.CodeInvalid, err)
	}
}

func TestZeroID(t *testing.T) {
	var zero identity.ID
	if !zero.IsZero() {
		t.Fatal("нулевой идентификатор не распознан как нулевой")
	}
	generated, err := identity.New()
	if err != nil {
		t.Fatalf("New() вернул неожиданную ошибку: %v", err)
	}
	if generated.IsZero() {
		t.Fatal("сгенерированный идентификатор распознан как нулевой")
	}
}

// newV7WithVariant создаёт UUIDv7 с указанным Variant для тестов разбора.
func newV7WithVariant(t *testing.T, variant byte) uuid.UUID {
	t.Helper()

	value, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("генерация UUIDv7 для теста не удалась: %v", err)
	}
	value.SetVariant(variant)
	return value
}

func TestParseAcceptsRFCVariant(t *testing.T) {
	id, err := identity.New()
	if err != nil {
		t.Fatalf("New() вернул неожиданную ошибку: %v", err)
	}
	// New() гарантированно создаёт UUIDv7 с RFC Variant;
	// Parse должен его принять.
	parsed, err := identity.Parse(id.String())
	if err != nil {
		t.Fatalf("Parse() отклонил идентификатор с корректным RFC Variant: %v", err)
	}
	if parsed != id {
		t.Fatalf("разобранный идентификатор не совпал с исходным: %s != %s", parsed, id)
	}
}

func TestParseRejectsWrongVariant(t *testing.T) {
	wrongVariants := []struct {
		name    string
		variant byte
	}{
		{"NCS", uuid.VariantNCS},
		{"Microsoft", uuid.VariantMicrosoft},
		{"Future", uuid.VariantFuture},
	}
	for _, tt := range wrongVariants {
		t.Run(tt.name, func(t *testing.T) {
			value := newV7WithVariant(t, tt.variant)
			_, err := identity.Parse(value.String())
			if err == nil {
				t.Fatalf("Parse() принял UUIDv7 с variant %s", tt.name)
			}
			if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
				t.Fatalf("Parse() вернул ошибку без кода %q: %v", domainerrors.CodeInvalid, err)
			}
		})
	}
}
