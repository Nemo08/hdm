package domain

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// newTestID — вспомогательный ID для тестов; паника при ошибке допустима.
func newTestID(t *testing.T) identity.ID {
	t.Helper()
	id, err := identity.New()
	if err != nil {
		t.Fatalf("identity.New() вернул ошибку: %v", err)
	}
	return id
}

func TestPersonFields(t *testing.T) {
	id := newTestID(t)
	appID := newTestID(t)
	birthID := newTestID(t)
	deathID := newTestID(t)
	parentID := newTestID(t)

	birth := &EventRef{id: birthID}
	death := &EventRef{id: deathID}

	p := Person{
		id: id,
		names: []Appellation{
			{
				id:       appID,
				value:    "Иван",
				datatype: semantic.URI("xsd:string"),
			},
		},
		birthEvent: birth,
		deathEvent: death,
		parents:    []PersonRef{{id: parentID}},
	}

	if p.ID() != id {
		t.Fatalf("ID() вернул %v, ожидалось %v", p.ID(), id)
	}
	names := p.Names()
	if len(names) != 1 {
		t.Fatalf("ожидалось 1 имя, получено %d", len(names))
	}
	if names[0].ID() != appID || names[0].Value() != "Иван" || names[0].Datatype() != semantic.URI("xsd:string") {
		t.Fatalf("поля Appellation прочитаны неверно: %+v", names[0])
	}
	if p.BirthEvent() == nil || p.BirthEvent().ID() != birthID {
		t.Fatal("BirthEvent() вернул unexpected ссылку")
	}
	if p.DeathEvent() == nil || p.DeathEvent().ID() != deathID {
		t.Fatal("DeathEvent() вернул unexpected ссылку")
	}
	parents := p.Parents()
	if len(parents) != 1 || parents[0].ID() != parentID {
		t.Fatalf("Parents() прочитаны неверно: %+v", parents)
	}
}

func TestPersonEmptyValues(t *testing.T) {
	var p Person

	if !p.ID().IsZero() {
		t.Fatal("у пустого Person ID должен быть нулевым")
	}
	if p.BirthEvent() != nil {
		t.Fatal("BirthEvent() должна быть nil для пустого Person")
	}
	if p.DeathEvent() != nil {
		t.Fatal("DeathEvent() должна быть nil для пустого Person")
	}
	if len(p.Names()) != 0 {
		t.Fatalf("Names() для пустого Person должны быть пустыми, получено %d", len(p.Names()))
	}
	if len(p.Parents()) != 0 {
		t.Fatalf("Parents() для пустого Person должны быть пустыми, получено %d", len(p.Parents()))
	}
}

func TestPersonSlicesAreCopies(t *testing.T) {
	p := Person{
		names:   []Appellation{{value: "Иван"}},
		parents: []PersonRef{{id: newTestID(t)}},
	}

	names := p.Names()
	names[0].value = "изменено"

	if p.names[0].value != "Иван" {
		t.Fatal("изменение полученного среза Names() повлияло на Person")
	}

	parents := p.Parents()
	parents[0] = PersonRef{}

	if p.parents[0].ID().IsZero() {
		t.Fatal("изменение полученного среза Parents() повлияло на Person")
	}
}

func TestEventFields(t *testing.T) {
	id := newTestID(t)
	typeURI := semantic.URI("urn:hdm:resource:type-1")
	participantID := newTestID(t)

	ts := &TimeSpan{
		id:                 newTestID(t),
		beginQualification: "1812",
		endQualification:   "1812",
	}

	e := Event{
		id: id,
		types: []semantic.URI{
			typeURI,
		},
		timeSpan:     ts,
		participants: []ActorRef{{id: participantID}},
	}

	if e.ID() != id {
		t.Fatalf("ID() вернул %v, ожидалось %v", e.ID(), id)
	}
	types := e.Types()
	if len(types) != 1 || types[0] != typeURI {
		t.Fatalf("Types() прочитаны неверно: %+v", types)
	}
	if e.TimeSpan() == nil || e.TimeSpan().ID() != ts.id {
		t.Fatal("TimeSpan() вернул unexpected ссылку")
	}
	if e.TimeSpan().BeginQualification() != "1812" || e.TimeSpan().EndQualification() != "1812" {
		t.Fatal("квалификации TimeSpan прочитаны неверно")
	}
	participants := e.Participants()
	if len(participants) != 1 || participants[0].ID() != participantID {
		t.Fatalf("Participants() прочитаны неверно: %+v", participants)
	}
}

func TestEventEmptyValues(t *testing.T) {
	var e Event

	if !e.ID().IsZero() {
		t.Fatal("у пустого Event ID должен быть нулевым")
	}
	if e.TimeSpan() != nil {
		t.Fatal("TimeSpan() должен быть nil для пустого Event")
	}
	if len(e.Types()) != 0 {
		t.Fatalf("Types() для пустого Event должны быть пустыми, получено %d", len(e.Types()))
	}
	if len(e.Participants()) != 0 {
		t.Fatalf("Participants() для пустого Event должны быть пустыми, получено %d", len(e.Participants()))
	}
}

func TestEventSlicesAreCopies(t *testing.T) {
	e := Event{
		types:        []semantic.URI{semantic.URI("urn:hdm:resource:type-1")},
		participants: []ActorRef{{id: newTestID(t)}},
	}

	types := e.Types()
	types[0] = semantic.URI("modified")

	if e.types[0] != semantic.URI("urn:hdm:resource:type-1") {
		t.Fatal("изменение полученного среза Types() повлияло на Event")
	}

	participants := e.Participants()
	participants[0] = ActorRef{}

	if e.participants[0].ID().IsZero() {
		t.Fatal("изменение полученного среза Participants() повлияло на Event")
	}
}

// Review Fix 001: геттеры ссылок должны возвращать копии,
// изменение которых не влияет на внутреннее состояние проекции.
func TestPointerGettersReturnCopies(t *testing.T) {
	birthID := newTestID(t)
	deathID := newTestID(t)
	tsID := newTestID(t)

	p := Person{
		birthEvent: &EventRef{id: birthID},
		deathEvent: &EventRef{id: deathID},
	}

	birth := p.BirthEvent()
	if birth == nil {
		t.Fatal("BirthEvent() вернула nil")
	}
	birth.id = newTestID(t)
	if p.birthEvent.ID() != birthID {
		t.Fatal("изменение через BirthEvent() повлияло на Person")
	}
	if p.BirthEvent().ID() != birthID {
		t.Fatal("повторный вызов BirthEvent() вернул изменённое значение")
	}

	death := p.DeathEvent()
	if death == nil {
		t.Fatal("DeathEvent() вернула nil")
	}
	death.id = newTestID(t)
	if p.deathEvent.ID() != deathID {
		t.Fatal("изменение через DeathEvent() повлияло на Person")
	}
	if p.DeathEvent().ID() != deathID {
		t.Fatal("повторный вызов DeathEvent() вернул изменённое значение")
	}

	e := Event{
		timeSpan: &TimeSpan{
			id:                 tsID,
			beginQualification: "1812",
			endQualification:   "1812",
		},
	}

	ts := e.TimeSpan()
	if ts == nil {
		t.Fatal("TimeSpan() вернула nil")
	}
	ts.id = newTestID(t)
	ts.beginQualification = "изменено"
	ts.endQualification = "изменено"
	if e.timeSpan.ID() != tsID ||
		e.timeSpan.beginQualification != "1812" ||
		e.timeSpan.endQualification != "1812" {
		t.Fatal("изменение через TimeSpan() повлияло на Event")
	}
	repeated := e.TimeSpan()
	if repeated.ID() != tsID ||
		repeated.BeginQualification() != "1812" ||
		repeated.EndQualification() != "1812" {
		t.Fatal("повторный вызов TimeSpan() вернул изменённое значение")
	}
}

func TestRefAndValueGetters(t *testing.T) {
	appID := newTestID(t)
	tsID := newTestID(t)
	actorID := newTestID(t)

	a := Appellation{
		id:       appID,
		value:    "Наполеон",
		datatype: semantic.URI("xsd:string"),
		language: "fr",
	}
	if a.ID() != appID || a.Value() != "Наполеон" || a.Datatype() != semantic.URI("xsd:string") || a.Language() != "fr" {
		t.Fatalf("поля Appellation прочитаны неверно: %+v", a)
	}

	ts := TimeSpan{id: tsID, beginQualification: "b", endQualification: "e"}
	if ts.ID() != tsID || ts.BeginQualification() != "b" || ts.EndQualification() != "e" {
		t.Fatalf("поля TimeSpan прочитаны неверно: %+v", ts)
	}

	pr := PersonRef{id: newTestID(t)}
	er := EventRef{id: newTestID(t)}
	ar := ActorRef{id: actorID}
	if pr.ID().IsZero() || er.ID().IsZero() || ar.ID() != actorID {
		t.Fatal("геттеры ID ссылок работают неверно")
	}
}
