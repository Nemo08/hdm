// Package identity предоставляет внутренний идентификатор объекта HDM.
package identity

import (
	"github.com/gofrs/uuid/v5"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
)

// ID — внутренний идентификатор объекта HDM.
//
// Основа — UUID версии 7 (RFC 9562): идентификатор не зависит от имени,
// типа, атрибутов или положения объекта и остаётся неизменным
// на протяжении жизненного цикла объекта.
//
// ID не предназначен для внешних идентификаторов (Wikidata QID,
// GeoNames ID и т.п.) и не должен становиться универсальным
// форматом для них.
type ID struct {
	value uuid.UUID
}

// New генерирует новый идентификатор на основе UUIDv7.
func New() (ID, error) {
	value, err := uuid.NewV7()
	if err != nil {
		return ID{}, domainerrors.Wrap(err, domainerrors.CodeInternal, "identity: генерация UUIDv7")
	}
	return ID{value: value}, nil
}

// Parse разбирает строковое представление идентификатора.
// Принимается только UUID версии 7 с RFC Variant (RFC 9562, раздел 3.1):
// проверяются и версия, и вариант раскладки.
func Parse(s string) (ID, error) {
	value, err := uuid.FromString(s)
	if err != nil {
		return ID{}, domainerrors.Wrap(err, domainerrors.CodeInvalid, "identity: некорректный идентификатор")
	}
	if value.Version() != 7 {
		return ID{}, domainerrors.Newf(domainerrors.CodeInvalid, "identity: идентификатор не является UUIDv7 (получена версия %d)", value.Version())
	}
	if value.Variant() != uuid.VariantRFC9562 {
		return ID{}, domainerrors.Newf(domainerrors.CodeInvalid, "identity: идентификатор не соответствует RFC Variant (получен вариант %d)", value.Variant())
	}
	return ID{value: value}, nil
}

// String возвращает стандартное строковое представление идентификатора.
func (id ID) String() string {
	return id.value.String()
}

// IsZero сообщает, является ли идентификатор нулевым значением.
func (id ID) IsZero() bool {
	return id.value == uuid.Nil
}
