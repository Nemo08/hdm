// Package domain содержит доменные типы прикладного слоя HDM
// поверх семантического графа (DEV-005).
//
// Типы Person и Event — минимальные проекции CIDOC CRM ресурсов,
// предоставляющие типобезопасный доступ к данным для прикладного кода.
package domain

import (
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// Person — проекция ресурса E21 Person (DEV-005 §3.1).
//
// Иммутабельный снимок состояния Resource на момент проекции.
// Связи с событиями и родителями представлены ссылками на ID,
// без рекурсивного вложения (решение DEV-005 §9.3).
type Person struct {
	id         identity.ID
	names      []Appellation
	birthEvent *EventRef
	deathEvent *EventRef
	parents    []PersonRef
}

// Appellation — значение имени Person (E41 Appellation, DEV-005 §3.1).
// Строковое содержимое извлекается через P190 "has symbolic content".
type Appellation struct {
	id       identity.ID
	value    string
	datatype semantic.URI
	language string
}

// PersonRef — ссылка на ресурс Person (E21) (DEV-005 §3.1).
type PersonRef struct {
	id identity.ID
}

// EventRef — ссылка на ресурс события (E5 или подкласс) (DEV-005 §3.1).
type EventRef struct {
	id identity.ID
}

// ID возвращает идентификатор Person.
func (p Person) ID() identity.ID {
	return p.id
}

// Names возвращает копию списка имён Person.
// Изменение полученного среза не влияет на Person.
func (p Person) Names() []Appellation {
	return copyAppellations(p.names)
}

// BirthEvent возвращает копию ссылки на событие рождения (P98i "was born")
// или nil, если связь отсутствует.
// Возвращаемый указатель не связан с внутренним состоянием Person.
func (p Person) BirthEvent() *EventRef {
	if p.birthEvent == nil {
		return nil
	}
	ref := *p.birthEvent
	return &ref
}

// DeathEvent возвращает копию ссылки на событие смерти (P100i "died in")
// или nil, если связь отсутствует.
// Возвращаемый указатель не связан с внутренним состоянием Person.
func (p Person) DeathEvent() *EventRef {
	if p.deathEvent == nil {
		return nil
	}
	ref := *p.deathEvent
	return &ref
}

// Parents возвращает копию списка ссылок на родителей Person (P152).
// Изменение полученного среза не влияет на Person.
func (p Person) Parents() []PersonRef {
	result := make([]PersonRef, len(p.parents))
	copy(result, p.parents)
	return result
}

// ID возвращает идентификатор linked ресурса Appellation.
func (a Appellation) ID() identity.ID {
	return a.id
}

// Value возвращает строковое значение имени.
func (a Appellation) Value() string {
	return a.value
}

// Datatype возвращает datatype значения (пустой URI, если не задан).
func (a Appellation) Datatype() semantic.URI {
	return a.datatype
}

// Language возвращает языковой тег значения (пустая строка, если не задан).
func (a Appellation) Language() string {
	return a.language
}

// ID возвращает идентификатор linked ресурса Person.
func (r PersonRef) ID() identity.ID {
	return r.id
}

// ID возвращает идентификатор linked ресурса события.
func (r EventRef) ID() identity.ID {
	return r.id
}

// copyAppellations возвращает копию среза Appellation.
func copyAppellations(src []Appellation) []Appellation {
	result := make([]Appellation, len(src))
	copy(result, src)
	return result
}
