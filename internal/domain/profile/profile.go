// Package profile предоставляет Semantic Support Profile — описание
// уровня поддержки CRM-конструкций прикладным слоем HDM (DEV-006).
//
// Profile — значение-объект, неизменяемый после создания: он хранит
// только метаданные уровней поддержки и не хранит данные Resource
// (DEV-006 §5.4).
package profile

import (
	"fmt"

	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// CRM URI, входящие в базовый профиль (DEV-006 §6.1).
// Канонический формат URI — официальные URI CIDOC CRM 7.1.3 (ADR-0001).
const (
	uriClassPerson = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")
	uriClassEvent  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")
)

// SupportLevel — уровень поддержки CRM-конструкции прикладным слоем
// (DEV-006 §3.2).
// Уровни образуют лестницу типизированного доступа:
// Opaque < ReadOnly < Partial < Full.
type SupportLevel int

const (
	// SupportUnknown означает, что конструкция не описана в профиле.
	// Нулевое значение SupportLevel: безопасное значение по умолчанию.
	SupportUnknown SupportLevel = iota
	// SupportOpaque означает, что конструкция сохраняется в Semantic Layer
	// без интерпретации прикладным слоем.
	SupportOpaque
	// SupportReadOnly означает типизированное чтение;
	// операции записи недоступны.
	SupportReadOnly
	// SupportPartial означает чтение плюс любое непустое собственное
	// подмножество операций записи: создание, редактирование, удаление.
	SupportPartial
	// SupportFull означает чтение и все операции записи:
	// создание, редактирование, удаление.
	SupportFull
)

// String возвращает строковое представление уровня (DEV-006 §5.3).
// Для некорректного числа возвращается формат "SupportLevel(<n>)".
func (l SupportLevel) String() string {
	switch l {
	case SupportUnknown:
		return "unknown"
	case SupportOpaque:
		return "opaque"
	case SupportReadOnly:
		return "readonly"
	case SupportPartial:
		return "partial"
	case SupportFull:
		return "full"
	default:
		return fmt.Sprintf("SupportLevel(%d)", int(l))
	}
}

// Entry — запись профиля для CRM-класса (DEV-006 §4.1):
// один ClassURI связывается с одним уровнем поддержки.
type Entry struct {
	ClassURI semantic.URI
	Level    SupportLevel
}

// Profile — Semantic Support Profile: описание уровня поддержки
// CRM-конструкций прикладным слоем. Неизменяем после создания:
// не имеет мутирующих методов, внутренняя карта не раскрывается
// (DEV-006 §5.4).
type Profile struct {
	entries map[semantic.URI]Entry
}

// Base возвращает базовый профиль Stage 0 (DEV-006 §6.1):
// ровно две записи — E21 Person и E5 Event, обе SupportReadOnly.
func Base() Profile {
	return Profile{
		entries: map[semantic.URI]Entry{
			uriClassPerson: {ClassURI: uriClassPerson, Level: SupportReadOnly},
			uriClassEvent:  {ClassURI: uriClassEvent, Level: SupportReadOnly},
		},
	}
}

// New создаёт Profile из записей. Отвергает некорректные записи:
// пустой ClassURI; уровень за пределами SupportOpaque–SupportFull
// (включая отрицательные и неопределённые значения и явный
// SupportUnknown); дублирующийся ClassURI. При любой ошибке
// возвращается нулевой Profile (DEV-006 §5.2).
func New(entries ...Entry) (Profile, error) {
	result := make(map[semantic.URI]Entry, len(entries))
	for _, e := range entries {
		if e.ClassURI == "" {
			return Profile{}, fmt.Errorf("profile: New: ClassURI не может быть пустым")
		}
		if e.Level < SupportOpaque || e.Level > SupportFull {
			return Profile{}, fmt.Errorf("profile: New: недопустимый уровень %s для класса %s",
				e.Level, e.ClassURI)
		}
		if _, exists := result[e.ClassURI]; exists {
			return Profile{}, fmt.Errorf("profile: New: дублирующийся ClassURI %s", e.ClassURI)
		}
		result[e.ClassURI] = e
	}
	return Profile{entries: result}, nil
}

// GetLevel возвращает уровень поддержки конструкции или SupportUnknown,
// если конструкция не описана в профиле (DEV-006 §5.3).
// Нулевой Profile (nil map) корректен: возвращается SupportUnknown.
func (p Profile) GetLevel(classURI semantic.URI) SupportLevel {
	e, ok := p.entries[classURI]
	if !ok {
		return SupportUnknown
	}
	return e.Level
}

// IsSupported возвращает true, если профиль описывает конструкцию
// и прикладной слой предоставляет типизированный доступ к ней
// (уровень не ниже SupportReadOnly) (DEV-006 §5.3).
// Метод не определяет доступность конкретных операций записи.
func (p Profile) IsSupported(classURI semantic.URI) bool {
	return p.GetLevel(classURI) >= SupportReadOnly
}
