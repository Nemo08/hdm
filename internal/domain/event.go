package domain

import (
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// Event — проекция ресурса E5 Event (DEV-005 §3.2).
//
// Иммутабельный снимок состояния Resource на момент проекции.
// Участники представлены ссылками на ID (E39 Actor),
// без рекурсивного вложения (решение DEV-005 §9.3).
type Event struct {
	id           identity.ID
	types        []semantic.URI
	timeSpan     *TimeSpan
	participants []ActorRef
}

// TimeSpan — текстовая квалификация временного диапазона события (E52, DEV-005 §3.2).
// BeginQualification и EndQualification — текстовые описания границ
// (P79/P80), а не сами временные интервалы.
type TimeSpan struct {
	id                 identity.ID
	beginQualification string
	endQualification   string
}

// ActorRef — ссылка на ресурс E39 Actor (DEV-005 §3.2).
// Используется в participants события: участник может быть
// Person (E21) или Group (E74).
type ActorRef struct {
	id identity.ID
}

// ID возвращает идентификатор Event.
func (e Event) ID() identity.ID {
	return e.id
}

// Types возвращает копию списка URI ссылок на ресурсы E55 Type (P2).
// Изменение полученного среза не влияет на Event.
func (e Event) Types() []semantic.URI {
	result := make([]semantic.URI, len(e.types))
	copy(result, e.types)
	return result
}

// TimeSpan возвращает копию ссылки на временной диапазон события (P4)
// или nil, если связь отсутствует.
// Возвращаемый указатель не связан с внутренним состоянием Event.
func (e Event) TimeSpan() *TimeSpan {
	if e.timeSpan == nil {
		return nil
	}
	ts := *e.timeSpan
	return &ts
}

// Participants возвращает копию списка ссылок на участников события (P11).
// Изменение полученного среза не влияет на Event.
func (e Event) Participants() []ActorRef {
	result := make([]ActorRef, len(e.participants))
	copy(result, e.participants)
	return result
}

// ID возвращает идентификатор linked ресурса Time-Span.
func (t TimeSpan) ID() identity.ID {
	return t.id
}

// BeginQualification возвращает текстовую квалификацию начала
// (P79 "beginning is qualified by").
func (t TimeSpan) BeginQualification() string {
	return t.beginQualification
}

// EndQualification возвращает текстовую квалификацию конца
// (P80 "end is qualified by").
func (t TimeSpan) EndQualification() string {
	return t.endQualification
}

// ID возвращает идентификатор linked ресурса Actor.
func (r ActorRef) ID() identity.ID {
	return r.id
}
