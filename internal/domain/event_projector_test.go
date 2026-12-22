package domain

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// newEventResource создаёт Resource с классом E5_Event.
func newEventResource(t *testing.T) *semantic.Resource {
	t.Helper()
	return newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event"))
}

// addStringProp добавляет в ресурс строковый Literal (xsd:string)
// значение свойства predicate.
func addStringProp(t *testing.T, res *semantic.Resource, predicate semantic.URI, value string) {
	t.Helper()
	lit, err := semantic.NewLiteral(value, semantic.URI("xsd:string"), "")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}
	if err := res.AddProp(predicate, lit); err != nil {
		t.Fatalf("AddProp(%s) вернул ошибку: %v", predicate, err)
	}
}

// newTimeSpanResource создаёт Resource класса E52_Time-Span
// с указанными текстовыми квалификациями границ; пустая строка —
// соответствующее свойство не добавляется.
func newTimeSpanResource(t *testing.T, beginQual, endQual string) *semantic.Resource {
	t.Helper()
	res := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E52_Time-Span"))
	if beginQual != "" {
		addStringProp(t, res, uriPropBeginningIsQualifiedBy, beginQual)
	}
	if endQual != "" {
		addStringProp(t, res, uriPropEndIsQualifiedBy, endQual)
	}
	return res
}

func TestProjectEventAllProperties(t *testing.T) {
	event := newEventResource(t)

	typeRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type"))
	tsRes := newTimeSpanResource(t, "1812", "октябрь 1812")
	actorRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor"))

	addLink(t, event, uriPropHasType, typeRes)
	addLink(t, event, uriPropHasTimeSpan, tsRes)
	addLink(t, event, uriPropHadParticipant, actorRes)

	r := NewInMemoryResolver()
	for _, res := range []*semantic.Resource{typeRes, tsRes, actorRes} {
		if err := r.Add(res); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}
	}

	got, err := ProjectEvent(event, r)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}
	if got.ID() != event.ID() {
		t.Fatalf("ID проекции %v не совпадает с ID Resource %v", got.ID(), event.ID())
	}
	types := got.Types()
	if len(types) != 1 || types[0] != semantic.NewURIRef(typeRes.ID()) {
		t.Fatalf("types прочитаны неверно: %v", types)
	}
	ts := got.TimeSpan()
	if ts == nil {
		t.Fatal("ожидался TimeSpan, получен nil")
	}
	if ts.ID() != tsRes.ID() {
		t.Fatalf("ID TimeSpan %v не совпадает с ID linked Resource %v", ts.ID(), tsRes.ID())
	}
	if ts.BeginQualification() != "1812" || ts.EndQualification() != "октябрь 1812" {
		t.Fatalf("квалификации границ прочитаны неверно: %q/%q",
			ts.BeginQualification(), ts.EndQualification())
	}
	participants := got.Participants()
	if len(participants) != 1 || participants[0].ID() != actorRes.ID() {
		t.Fatalf("participants прочитаны неверно: %+v", participants)
	}
}

func TestProjectEventMultipleTypesPreserveOrder(t *testing.T) {
	event := newEventResource(t)

	first := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type"))
	second := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type"))

	// Порядок значений P2 должен сохраняться.
	addLink(t, event, uriPropHasType, second)
	addLink(t, event, uriPropHasType, first)

	r := NewInMemoryResolver()
	if err := r.Add(first); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(second); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectEvent(event, r)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}
	types := got.Types()
	if len(types) != 2 {
		t.Fatalf("ожидалось 2 типа, получено %d", len(types))
	}
	if types[0] != semantic.NewURIRef(second.ID()) || types[1] != semantic.NewURIRef(first.ID()) {
		t.Fatal("порядок типов не сохранён")
	}
}

func TestProjectEventMultipleParticipantsPreserveOrder(t *testing.T) {
	event := newEventResource(t)

	first := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor"))
	second := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor"))

	// Порядок значений P11 должен сохраняться.
	addLink(t, event, uriPropHadParticipant, second)
	addLink(t, event, uriPropHadParticipant, first)

	r := NewInMemoryResolver()
	if err := r.Add(first); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(second); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectEvent(event, r)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}
	participants := got.Participants()
	if len(participants) != 2 {
		t.Fatalf("ожидалось 2 участника, получено %d", len(participants))
	}
	if participants[0].ID() != second.ID() || participants[1].ID() != first.ID() {
		t.Fatal("порядок участников не сохранён")
	}
}

// TestProjectEventMissingProperties: отсутствующие P2/P11 дают
// инициализированные пустые срезы, отсутствующий P4 — nil.
func TestProjectEventMissingProperties(t *testing.T) {
	event := newEventResource(t)
	r := NewInMemoryResolver()

	got, err := ProjectEvent(event, r)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}
	// Проверяются внутренние поля: публичные геттеры Types()/Participants()
	// вернули бы непустые срезы даже при nil внутри Event.
	if got.types == nil {
		t.Fatal("types должен быть инициализированным пустым срезом при отсутствии P2")
	}
	if got.participants == nil {
		t.Fatal("participants должен быть инициализированным пустым срезом при отсутствии P11")
	}
	if got.timeSpan != nil {
		t.Fatal("timeSpan должен быть nil при отсутствии P4")
	}
}

func TestProjectEventTimeSpanQualifications(t *testing.T) {
	tests := []struct {
		name      string
		begin     string
		end       string
		wantBegin string
		wantEnd   string
	}{
		{
			name:      "обе квалификации",
			begin:     "1812",
			end:       "октябрь 1812",
			wantBegin: "1812",
			wantEnd:   "октябрь 1812",
		},
		{
			name:      "только P79",
			begin:     "1812",
			wantBegin: "1812",
		},
		{
			name:    "только P80",
			end:     "октябрь 1812",
			wantEnd: "октябрь 1812",
		},
		{
			name: "ни P79 ни P80",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event := newEventResource(t)
			tsRes := newTimeSpanResource(t, tt.begin, tt.end)
			addLink(t, event, uriPropHasTimeSpan, tsRes)

			r := NewInMemoryResolver()
			if err := r.Add(tsRes); err != nil {
				t.Fatalf("Add() вернул ошибку: %v", err)
			}

			got, err := ProjectEvent(event, r)
			if err != nil {
				t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
			}
			ts := got.TimeSpan()
			if ts == nil {
				t.Fatal("ожидался TimeSpan, получен nil")
			}
			if ts.BeginQualification() != tt.wantBegin || ts.EndQualification() != tt.wantEnd {
				t.Fatalf("квалификации границ %q/%q, ожидалось %q/%q",
					ts.BeginQualification(), ts.EndQualification(), tt.wantBegin, tt.wantEnd)
			}
		})
	}
}

// TestProjectEventTimeSpanMultipleQualificationsUsesFirst: при нескольких
// значениях P79/P80 сохраняется первое (DEV-005 §3.2).
func TestProjectEventTimeSpanMultipleQualificationsUsesFirst(t *testing.T) {
	event := newEventResource(t)
	tsRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E52_Time-Span"))
	addStringProp(t, tsRes, uriPropBeginningIsQualifiedBy, "первая")
	addStringProp(t, tsRes, uriPropBeginningIsQualifiedBy, "вторая")
	addStringProp(t, tsRes, uriPropEndIsQualifiedBy, "конец")

	addLink(t, event, uriPropHasTimeSpan, tsRes)

	r := NewInMemoryResolver()
	if err := r.Add(tsRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectEvent(event, r)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}
	ts := got.TimeSpan()
	if ts == nil {
		t.Fatal("ожидался TimeSpan, получен nil")
	}
	if ts.BeginQualification() != "первая" {
		t.Fatalf("ожидалось первое значение P79 %q, получено %q", "первая", ts.BeginQualification())
	}
	if ts.EndQualification() != "конец" {
		t.Fatalf("ожидалось значение P80 %q, получено %q", "конец", ts.EndQualification())
	}
}

func TestProjectEventTimeSpanNonLiteralQualification(t *testing.T) {
	for _, prop := range []semantic.URI{uriPropBeginningIsQualifiedBy, uriPropEndIsQualifiedBy} {
		t.Run(string(prop), func(t *testing.T) {
			event := newEventResource(t)
			tsRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E52_Time-Span"))
			// Некорректный тип значения квалификации: URI вместо Literal.
			if err := tsRes.AddProp(prop, semantic.URI("urn:hdm:resource:some-value")); err != nil {
				t.Fatalf("AddProp() вернул ошибку: %v", err)
			}
			addLink(t, event, uriPropHasTimeSpan, tsRes)

			r := NewInMemoryResolver()
			if err := r.Add(tsRes); err != nil {
				t.Fatalf("Add() вернул ошибку: %v", err)
			}

			_, err := ProjectEvent(event, r)
			if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
				t.Fatalf("ожидался CodeInvalid для не-Literal значения %s, получено: %v", prop, err)
			}
		})
	}
}

func TestProjectEventLiteralInsteadOfRef(t *testing.T) {
	for _, prop := range []semantic.URI{uriPropHasType, uriPropHasTimeSpan, uriPropHadParticipant} {
		t.Run(string(prop), func(t *testing.T) {
			event := newEventResource(t)
			addStringProp(t, event, prop, "вместо ссылки")

			r := NewInMemoryResolver()
			_, err := ProjectEvent(event, r)
			if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
				t.Fatalf("ожидался CodeInvalid для Literal вместо ссылки в %s, получено: %v", prop, err)
			}
		})
	}
}

func TestProjectEventInvalidInternalRef(t *testing.T) {
	for _, prop := range []semantic.URI{uriPropHasType, uriPropHasTimeSpan, uriPropHadParticipant} {
		t.Run(string(prop), func(t *testing.T) {
			event := newEventResource(t)
			// URI с некорректным UUID в качестве значения свойства.
			if err := event.AddProp(prop, semantic.URI("urn:hdm:resource:not-a-uuid")); err != nil {
				t.Fatalf("AddProp() вернул ошибку: %v", err)
			}

			r := NewInMemoryResolver()
			_, err := ProjectEvent(event, r)
			if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
				t.Fatalf("ожидался CodeInvalid для некорректной внутренней URI в %s, получено: %v", prop, err)
			}
		})
	}
}

func TestProjectEventMissingLinkedResource(t *testing.T) {
	tests := []struct {
		prop  semantic.URI
		class semantic.URI
	}{
		{uriPropHasType, uriClassType},
		{uriPropHasTimeSpan, uriClassTimeSpan},
		{uriPropHadParticipant, uriClassActor},
	}

	for _, tt := range tests {
		t.Run(string(tt.prop), func(t *testing.T) {
			event := newEventResource(t)
			// Ссылка на валидный UUID ресурса ожидаемого класса,
			// но ресурс не зарегистрирован в Resolver.
			target := newClassResource(t, tt.class)
			addLink(t, event, tt.prop, target)

			r := NewInMemoryResolver()
			_, err := ProjectEvent(event, r)
			if !domainerrors.IsCode(err, domainerrors.CodeNotFound) {
				t.Fatalf("ожидался CodeNotFound для отсутствующего linked ресурса %s, получено: %v", tt.prop, err)
			}
		})
	}
}

func TestProjectEventNilResolvedResource(t *testing.T) {
	for _, prop := range []semantic.URI{uriPropHasType, uriPropHasTimeSpan, uriPropHadParticipant} {
		t.Run(string(prop), func(t *testing.T) {
			event := newEventResource(t)
			targetID := newTestID(t)
			if err := event.AddProp(prop, semantic.NewURIRef(targetID)); err != nil {
				t.Fatalf("AddProp() вернул ошибку: %v", err)
			}

			_, err := ProjectEvent(event, nilResourceResolver{})
			if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
				t.Fatalf("ожидался CodeInvalid при (nil, nil) от Resolver для %s, получено: %v", prop, err)
			}
		})
	}
}

func TestProjectEventWrongLinkedClass(t *testing.T) {
	tests := []struct {
		prop       semantic.URI
		wrongClass semantic.URI
	}{
		{uriPropHasType, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")},
		{uriPropHasTimeSpan, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")},
		// E21 Person является подклассом E39 Actor, но класса E39_Actor
		// не содержит: проверка иерархии подклассов не выполняется (DEV-005 §6.4.1).
		{uriPropHadParticipant, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")},
	}

	for _, tt := range tests {
		t.Run(string(tt.prop), func(t *testing.T) {
			event := newEventResource(t)
			wrong := newClassResource(t, tt.wrongClass)
			addLink(t, event, tt.prop, wrong)

			r := NewInMemoryResolver()
			if err := r.Add(wrong); err != nil {
				t.Fatalf("Add() вернул ошибку: %v", err)
			}

			_, err := ProjectEvent(event, r)
			if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
				t.Fatalf("ожидался CodeInvalid для linked ресурса без ожидаемого класса в %s, получено: %v", tt.prop, err)
			}
		})
	}
}

// TestProjectEventMultipleTimeSpanValues: поле модели проекции одиночное,
// поэтому несколько значений P4 — ошибка CodeInvalid, без неявного выбора
// и без молчаливого отбрасывания значений.
func TestProjectEventMultipleTimeSpanValues(t *testing.T) {
	first := newTimeSpanResource(t, "начало 1", "")
	second := newTimeSpanResource(t, "начало 2", "")

	event := newEventResource(t)
	addLink(t, event, uriPropHasTimeSpan, first)
	addLink(t, event, uriPropHasTimeSpan, second)

	r := NewInMemoryResolver()
	if err := r.Add(first); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(second); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	_, err := ProjectEvent(event, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для нескольких значений P4, получено: %v", err)
	}
}

func TestProjectEventNilResource(t *testing.T) {
	r := NewInMemoryResolver()

	_, err := ProjectEvent(nil, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для nil Resource, получено: %v", err)
	}
}

func TestProjectEventNilResolver(t *testing.T) {
	event := newEventResource(t)

	_, err := ProjectEvent(event, nil)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для nil Resolver, получено: %v", err)
	}
}

func TestProjectEventZeroValueResource(t *testing.T) {
	r := NewInMemoryResolver()
	var event semantic.Resource // zero-value: ID нулевой

	_, err := ProjectEvent(&event, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для zero-value Resource, получено: %v", err)
	}
}

func TestProjectEventWrongClass(t *testing.T) {
	person := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person"))

	r := NewInMemoryResolver()
	_, err := ProjectEvent(person, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для Resource без класса E5_Event, получено: %v", err)
	}
}

func TestProjectEventDoesNotModifySource(t *testing.T) {
	event := newEventResource(t)
	typeRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type"))
	tsRes := newTimeSpanResource(t, "1812", "1813")
	actorRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor"))
	addLink(t, event, uriPropHasType, typeRes)
	addLink(t, event, uriPropHasTimeSpan, tsRes)
	addLink(t, event, uriPropHadParticipant, actorRes)

	r := NewInMemoryResolver()
	for _, res := range []*semantic.Resource{typeRes, tsRes, actorRes} {
		if err := r.Add(res); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}
	}

	eventClassesBefore := len(event.Classes())
	p2Before := len(event.Props(uriPropHasType))
	p4Before := len(event.Props(uriPropHasTimeSpan))
	p11Before := len(event.Props(uriPropHadParticipant))
	tsP79Before := len(tsRes.Props(uriPropBeginningIsQualifiedBy))
	tsP80Before := len(tsRes.Props(uriPropEndIsQualifiedBy))

	if _, err := ProjectEvent(event, r); err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}

	if len(event.Classes()) != eventClassesBefore {
		t.Fatal("ProjectEvent изменил классы исходного Resource")
	}
	if len(event.Props(uriPropHasType)) != p2Before {
		t.Fatal("ProjectEvent изменил значения P2 исходного Resource")
	}
	if len(event.Props(uriPropHasTimeSpan)) != p4Before {
		t.Fatal("ProjectEvent изменил значения P4 исходного Resource")
	}
	if len(event.Props(uriPropHadParticipant)) != p11Before {
		t.Fatal("ProjectEvent изменил значения P11 исходного Resource")
	}
	if len(tsRes.Props(uriPropBeginningIsQualifiedBy)) != tsP79Before {
		t.Fatal("ProjectEvent изменил значения P79 linked Resource")
	}
	if len(tsRes.Props(uriPropEndIsQualifiedBy)) != tsP80Before {
		t.Fatal("ProjectEvent изменил значения P80 linked Resource")
	}
}

// TestProjectEventUnknownPropertiesDoNotBlockProjection: неизвестные
// проектору свойства не блокируют успешную проекцию Event и остаются
// в исходном Resource (DEV-005 §6.5). Предикаты намеренно тестовые
// (urn:hdm:test:*), а не CRM — см. комментарий Person-варианта теста.
func TestProjectEventUnknownPropertiesDoNotBlockProjection(t *testing.T) {
	unknownProp := semantic.URI("urn:hdm:test:UnknownProperty")
	unknownLink := semantic.URI("urn:hdm:test:UnknownLink")

	event := newEventResource(t)
	typeRes := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type"))
	addLink(t, event, uriPropHasType, typeRes)

	addStringProp(t, event, unknownProp, "заметка")
	if err := event.AddProp(unknownLink, semantic.URI("urn:hdm:test:UnknownTarget")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	if len(event.Props(unknownProp)) != 1 || len(event.Props(unknownLink)) != 1 {
		t.Fatal("фикстура: неизвестные свойства не добавлены в Resource")
	}

	r := NewInMemoryResolver()
	if err := r.Add(typeRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectEvent(event, r)
	if err != nil {
		t.Fatalf("ProjectEvent() не должен падать из-за неизвестных свойств: %v", err)
	}
	if got.ID() != event.ID() {
		t.Fatalf("ID проекции %v не совпадает с ID Resource %v", got.ID(), event.ID())
	}
	types := got.Types()
	if len(types) != 1 || types[0] != semantic.NewURIRef(typeRes.ID()) {
		t.Fatalf("известные данные извлечены неверно при наличии неизвестных свойств: %v", types)
	}

	// Неизвестные свойства остаются в исходном Resource (DEV-005 §6.5).
	if len(event.Props(unknownProp)) != 1 || len(event.Props(unknownLink)) != 1 {
		t.Fatal("ProjectEvent должна оставить неизвестные свойства в исходном Resource")
	}
}
