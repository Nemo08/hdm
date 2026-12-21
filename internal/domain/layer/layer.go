// Package layer предоставляет минимальный доменный объект Layer —
// самостоятельный логический набор исторических данных.
//
// На текущем этапе (DEV-002) реализованы только идентичность и имя.
package layer

import (
	"strings"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
)

// Layer — логический набор исторических данных.
//
// Идентичность Layer задаётся при создании и не изменяется;
// имя может изменяться переименованием.
type Layer struct {
	id   identity.ID
	name string
}

// New создаёт Layer с указанным именем.
//
// Имя обязательно: пустое имя или имя, состоящее только из пробелов,
// отклоняется. Пробелы по краям имени обрезаются.
func New(name string) (Layer, error) {
	normalized, err := normalizeName(name)
	if err != nil {
		return Layer{}, err
	}

	id, err := identity.New()
	if err != nil {
		return Layer{}, err
	}

	return Layer{id: id, name: normalized}, nil
}

// ID возвращает идентификатор Layer.
func (l Layer) ID() identity.ID {
	return l.id
}

// Name возвращает имя Layer.
func (l Layer) Name() string {
	return l.name
}

// Rename переименовывает Layer.
//
// Действуют те же правила, что и при создании: имя обязательно,
// пробелы по краям обрезаются. При ошибке объект не изменяется.
func (l *Layer) Rename(name string) error {
	normalized, err := normalizeName(name)
	if err != nil {
		return err
	}

	l.name = normalized
	return nil
}

// normalizeName проверяет имя и обрезает пробелы по краям.
func normalizeName(name string) (string, error) {
	normalized := strings.TrimSpace(name)
	if normalized == "" {
		return "", domainerrors.New(domainerrors.CodeInvalid, "layer: имя обязательно и не может состоять только из пробелов")
	}
	return normalized, nil
}
