package domain

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// newPersonResource создаёт Resource с классом E21_Person.
func newPersonResource(t *testing.T) *semantic.Resource {
	t.Helper()
	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := res.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	return &res
}

// newAppellationResource создаёт Resource с классом E41_Appellation.
// Если addP190 — добавляет P190 с указанным Literal.
func newAppellationResource(t *testing.T, addP190 bool) *semantic.Resource {
	t.Helper()
	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := res.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	if addP190 {
		lit, err := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
		if err != nil {
			t.Fatalf("NewLiteral() вернул ошибку: %v", err)
		}
		if err := res.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content"), lit); err != nil {
			t.Fatalf("AddProp() вернул ошибку: %v", err)
		}
	}
	return &res
}

// addP1 добавляет в person ссылку на appRes через P1.
func addP1(t *testing.T, person *semantic.Resource, appRes *semantic.Resource) {
	t.Helper()
	if err := person.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"),
		semantic.NewURIRef(appRes.ID())); err != nil {
		t.Fatalf("AddProp(P1) вернул ошибку: %v", err)
	}
}

func TestProjectPersonWithoutP1(t *testing.T) {
	person := newPersonResource(t)
	r := NewInMemoryResolver()

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	if got.ID() != person.ID() {
		t.Fatalf("ID проекции %v не совпадает с ID Resource %v", got.ID(), person.ID())
	}
	if len(got.Names()) != 0 {
		t.Fatalf("ожидалось 0 имён, получено %d", len(got.Names()))
	}
}

func TestProjectPersonSingleAppellation(t *testing.T) {
	person := newPersonResource(t)
	appRes := newAppellationResource(t, true)
	addP1(t, person, appRes)

	r := NewInMemoryResolver()
	if err := r.Add(appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	if len(got.Names()) != 1 {
		t.Fatalf("ожидалось 1 имя, получено %d", len(got.Names()))
	}
	if got.Names()[0].ID() != appRes.ID() {
		t.Fatalf("ID Appellation %v не совпадает с ID linked Resource %v",
			got.Names()[0].ID(), appRes.ID())
	}
	if got.Names()[0].Value() != "Иван" {
		t.Fatalf("Value %q не совпадает с ожидаемым", got.Names()[0].Value())
	}
	if got.Names()[0].Datatype() != semantic.URI("xsd:string") {
		t.Fatalf("Datatype %q не совпадает с ожидаемым", got.Names()[0].Datatype())
	}
}

func TestProjectPersonAppellationWithLanguage(t *testing.T) {
	person := newPersonResource(t)

	appRes, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := appRes.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	lit, err := semantic.NewLiteral("Napoléon", "", "fr")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}
	if err := appRes.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content"), lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	addP1(t, person, &appRes)

	r := NewInMemoryResolver()
	if err := r.Add(&appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	if len(got.Names()) != 1 {
		t.Fatalf("ожидалось 1 имя, получено %d", len(got.Names()))
	}
	if got.Names()[0].Value() != "Napoléon" || got.Names()[0].Language() != "fr" {
		t.Fatalf("Value/Language перенесены неверно: %q/%q",
			got.Names()[0].Value(), got.Names()[0].Language())
	}
	if got.Names()[0].Datatype() != "" {
		t.Fatalf("Datatype должен быть пустым, получен %q", got.Names()[0].Datatype())
	}
}

func TestProjectPersonMultipleAppellationsPreserveOrder(t *testing.T) {
	person := newPersonResource(t)

	first := newAppellationResource(t, true)
	second := newAppellationResource(t, true)

	// Порядок значений P1 должен сохраняться.
	addP1(t, person, second)
	addP1(t, person, first)

	r := NewInMemoryResolver()
	if err := r.Add(first); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(second); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	names := got.Names()
	if len(names) != 2 {
		t.Fatalf("ожидалось 2 имени, получено %d", len(names))
	}
	if names[0].ID() != second.ID() || names[1].ID() != first.ID() {
		t.Fatal("порядок Appellation не сохранён")
	}
}

func TestProjectPersonAppellationWithoutP190(t *testing.T) {
	person := newPersonResource(t)
	appRes := newAppellationResource(t, false) // без P190
	addP1(t, person, appRes)

	r := NewInMemoryResolver()
	if err := r.Add(appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() не должен падать при отсутствии P190: %v", err)
	}
	if len(got.Names()) != 1 {
		t.Fatalf("ожидалось 1 имя, получено %d", len(got.Names()))
	}
	if got.Names()[0].ID() != appRes.ID() {
		t.Fatal("ID Appellation не сохранён")
	}
	if got.Names()[0].Value() != "" || got.Names()[0].Datatype() != "" || got.Names()[0].Language() != "" {
		t.Fatal("строковые поля Appellation должны остаться пустыми при отсутствии P190")
	}
}

// TestProjectPersonMultipleP190ValuesUsesFirst: при нескольких значениях P190
// у linked E41 Appellation в проекцию сохраняется первое значение
// (DEV-005 §3.1, §6.3). Остальные значения отбрасываются как ограничение
// минимальной проекции (строковое поле value), без ошибки.
func TestProjectPersonMultipleP190ValuesUsesFirst(t *testing.T) {
	person := newPersonResource(t)
	appRes := newAppellationResource(t, false)

	const p190 = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content")

	// Precondition: оба значения P190 действительно добавлены
	// (AddProp не дублирует одинаковые значения).
	addStringProp(t, appRes, p190, "Иван")
	second, err := semantic.NewLiteral("Хозе", semantic.URI(""), "es")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}
	if err := appRes.AddProp(p190, second); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	if len(appRes.Props(p190)) != 2 {
		t.Fatalf("фикстура: ожидалось 2 значения P190, получено %d", len(appRes.Props(p190)))
	}

	addP1(t, person, appRes)

	r := NewInMemoryResolver()
	if err := r.Add(appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	names := got.Names()
	if len(names) != 1 {
		t.Fatalf("ожидалось 1 имя, получено %d", len(names))
	}
	if names[0].ID() != appRes.ID() {
		t.Fatalf("ID Appellation %v не совпадает с ID linked Resource %v", names[0].ID(), appRes.ID())
	}
	// Второе значение отличается по всем полям Literal (value, datatype,
	// language), поэтому случайный выбор последнего также был бы ловлен.
	if names[0].Value() != "Иван" {
		t.Fatalf("ожидалось первое значение P190 %q, получено %q", "Иван", names[0].Value())
	}
	if names[0].Datatype() != semantic.URI("xsd:string") {
		t.Fatalf("Datatype первого значения P190 должен быть %q, получен %q", "xsd:string", names[0].Datatype())
	}
	if names[0].Language() != "" {
		t.Fatalf("Language первого значения P190 должен быть пустым, получен %q", names[0].Language())
	}
}

func TestProjectPersonNilResource(t *testing.T) {
	r := NewInMemoryResolver()

	_, err := ProjectPerson(nil, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для nil Resource, получено: %v", err)
	}
}

func TestProjectPersonNilResolver(t *testing.T) {
	person := newPersonResource(t)

	_, err := ProjectPerson(person, profile.Base(), nil)
	requireCodeInvalid(t, err, "для nil Resolver")
}

func TestProjectPersonZeroValueResource(t *testing.T) {
	r := NewInMemoryResolver()
	var person semantic.Resource // zero-value: ID нулевой

	_, err := ProjectPerson(&person, profile.Base(), r)
	requireCodeInvalid(t, err, "для zero-value Resource")
}

func TestProjectPersonWrongClass(t *testing.T) {
	event, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := event.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err = ProjectPerson(&event, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для Resource без класса E21_Person, получено: %v", err)
	}
}

func TestProjectPersonLiteralInP1(t *testing.T) {
	person := newPersonResource(t)

	lit, err := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}
	if err := person.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"), lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err = ProjectPerson(person, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для Literal вместо ссылки в P1, получено: %v", err)
	}
}

func TestProjectPersonInvalidInternalURI(t *testing.T) {
	person := newPersonResource(t)

	// URI с некорректным UUID в качестве значения P1.
	if err := person.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"),
		semantic.URI("urn:hdm:resource:not-a-uuid")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err := ProjectPerson(person, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для некорректной внутренней URI, получено: %v", err)
	}
}

func TestProjectPersonMissingLinkedResource(t *testing.T) {
	person := newPersonResource(t)

	// Ссылка на валидный UUID, но ресурс не зарегистрирован в Resolver.
	unregistered, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	addP1(t, person, &unregistered)

	r := NewInMemoryResolver()
	_, err = ProjectPerson(person, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeNotFound) {
		t.Fatalf("ожидался CodeNotFound для отсутствующего linked ресурса, получено: %v", err)
	}
}

func TestProjectPersonWrongLinkedClass(t *testing.T) {
	person := newPersonResource(t)

	// Linked ресурс без класса E41_Appellation.
	wrong, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := wrong.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E74_Group")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	addP1(t, person, &wrong)

	r := NewInMemoryResolver()
	if err := r.Add(&wrong); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	_, err = ProjectPerson(person, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для linked ресурса без класса E41, получено: %v", err)
	}
}

func TestProjectPersonURIInsteadOfLiteralInP190(t *testing.T) {
	person := newPersonResource(t)

	appRes, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := appRes.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	// P190 с URI вместо ожидаемого Literal.
	if err := appRes.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content"),
		semantic.URI("urn:hdm:resource:some-value")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	addP1(t, person, &appRes)

	r := NewInMemoryResolver()
	if err := r.Add(&appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	_, err = ProjectPerson(person, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для URI вместо Literal в P190, получено: %v", err)
	}
}

func TestProjectPersonDoesNotModifySource(t *testing.T) {
	person := newPersonResource(t)
	appRes := newAppellationResource(t, true)
	addP1(t, person, appRes)

	r := NewInMemoryResolver()
	if err := r.Add(appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	classesBefore := len(person.Classes())
	propsBefore := len(person.Props(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")))

	if _, err := ProjectPerson(person, profile.Base(), r); err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}

	if len(person.Classes()) != classesBefore {
		t.Fatal("ProjectPerson изменил классы исходного Resource")
	}
	if len(person.Props(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"))) != propsBefore {
		t.Fatal("ProjectPerson изменил значения P1 исходного Resource")
	}
}

// Review Fix 002: при отсутствии P1 names должны быть инициализированным
// пустым срезом, а не nil.
func TestProjectPersonEmptyNamesNotNil(t *testing.T) {
	person := newPersonResource(t)
	r := NewInMemoryResolver()

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	// Проверяется внутреннее поле: публичный геттер Names() через copyAppellations
	// вернул бы непустой срез даже при nil внутри Person.
	if got.names == nil {
		t.Fatal("names должен быть инициализированным пустым срезом при отсутствии P1")
	}
}

// nilResourceResolver — некорректная реализация Resolver,
// возвращающая (nil, nil) (Review Fix 002).
type nilResourceResolver struct{}

func (nilResourceResolver) Resolve(_ identity.ID) (*semantic.Resource, error) {
	return nil, nil //nolint:nilnil // намеренный сбойный дубль Resolver (Review Fix 002)
}

func TestProjectPersonNilResolvedResource(t *testing.T) {
	person := newPersonResource(t)

	appID := newTestID(t)
	if err := person.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"),
		semantic.NewURIRef(appID)); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	_, err := ProjectPerson(person, profile.Base(), nilResourceResolver{})
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid при (nil, nil) от Resolver, получено: %v", err)
	}
}

// newClassResource создаёт Resource с указанным классом (без свойств).
func newClassResource(t *testing.T, class semantic.URI) *semantic.Resource {
	t.Helper()
	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := res.AddClass(class); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	return &res
}

// addLink добавляет в person значение свойства predicate —
// внутреннюю ссылку на target.
func addLink(t *testing.T, person *semantic.Resource, predicate semantic.URI, target *semantic.Resource) {
	t.Helper()
	if err := person.AddProp(predicate, semantic.NewURIRef(target.ID())); err != nil {
		t.Fatalf("AddProp(%s) вернул ошибку: %v", predicate, err)
	}
}

// requireCodeInvalid проверяет, что err содержит код CodeInvalid.
// context поясняет, для какого случая проверяется ошибка
// (например, "для zero-value Resource").
func requireCodeInvalid(t *testing.T, err error, context string) {
	t.Helper()
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid %s, получено: %v", context, err)
	}
}

// hasID — общий интерфейс для ссылок проекций (PersonRef, ActorRef),
// используемый generic-хелперами проверки порядка связи.
type hasID interface {
	ID() identity.ID
}

// requireLinkOrderPreserved проверяет сохранение порядка значений свойства-связи:
// в source добавляются две ссылки на ресурсы класса targetClass в порядке
// second, first; projector проектирует source; refs извлекает из проекции
// список ссылок. Ожидаемый порядок ID совпадает с порядком вставки.
func requireLinkOrderPreserved[T any, R hasID](
	t *testing.T,
	source *semantic.Resource,
	projector func(*semantic.Resource, profile.Profile, Resolver) (T, error),
	predicate semantic.URI,
	targetClass semantic.URI,
	refs func(T) []R,
) {
	t.Helper()

	first := newClassResource(t, targetClass)
	second := newClassResource(t, targetClass)

	addLink(t, source, predicate, second)
	addLink(t, source, predicate, first)

	r := NewInMemoryResolver()
	if err := r.Add(first); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(second); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	// Профиль базовый: хелперы проверяют поведение проекции ссылок,
	// а не поведение проверки профиля (DEV-006 §8.2 покрывается отдельно).
	got, err := projector(source, profile.Base(), r)
	if err != nil {
		t.Fatalf("projector вернул ошибку: %v", err)
	}
	list := refs(got)
	if len(list) != 2 {
		t.Fatalf("ожидалось 2 элемента, получено %d", len(list))
	}
	if list[0].ID() != second.ID() || list[1].ID() != first.ID() {
		t.Fatal("порядок linked ресурсов не сохранён")
	}
}

// requireMissingLinkedResource проверяет сценарий: в source добавляется
// ссылка на ресурс класса targetClass с валидным UUID, но ресурс не
// зарегистрирован в Resolver; projector должен вернуть ошибку CodeNotFound.
func requireMissingLinkedResource[T any](
	t *testing.T,
	source *semantic.Resource,
	projector func(*semantic.Resource, profile.Profile, Resolver) (T, error),
	predicate semantic.URI,
	targetClass semantic.URI,
) {
	t.Helper()

	target := newClassResource(t, targetClass)
	addLink(t, source, predicate, target)

	r := NewInMemoryResolver()
	// Профиль базовый: хелперы проверяют поведение проекции ссылок,
	// а не поведение проверки профиля (DEV-006 §8.2 покрывается отдельно).
	_, err := projector(source, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeNotFound) {
		t.Fatalf("ожидался CodeNotFound для отсутствующего linked ресурса %s, получено: %v", predicate, err)
	}
}

// TestProjectPersonBirthAndDeathEvents проверяет, что P98i/P100i дают ссылки
// на соответствующие события с ID linked ресурса, а поле другого события
// остаётся nil при отсутствии свойства.
func TestProjectPersonBirthAndDeathEvents(t *testing.T) {
	tests := []struct {
		name       string
		predicate  semantic.URI
		eventClass semantic.URI
		eventOf    func(*Person) *EventRef
		otherOf    func(*Person) *EventRef
	}{
		{
			name:       "P98i",
			predicate:  uriPropWasBorn,
			eventClass: uriClassBirth,
			eventOf:    (*Person).BirthEvent,
			otherOf:    (*Person).DeathEvent,
		},
		{
			name:       "P100i",
			predicate:  uriPropDiedIn,
			eventClass: uriClassDeath,
			eventOf:    (*Person).DeathEvent,
			otherOf:    (*Person).BirthEvent,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			person := newPersonResource(t)
			event := newClassResource(t, tt.eventClass)
			addLink(t, person, tt.predicate, event)

			r := NewInMemoryResolver()
			if err := r.Add(event); err != nil {
				t.Fatalf("Add() вернул ошибку: %v", err)
			}

			got, err := ProjectPerson(person, profile.Base(), r)
			if err != nil {
				t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
			}
			if tt.eventOf(got) == nil {
				t.Fatal("ожидалась ссылка на событие, получен nil")
			}
			if tt.eventOf(got).ID() != event.ID() {
				t.Fatalf("ID события %v не совпадает с ID linked Resource %v",
					tt.eventOf(got).ID(), event.ID())
			}
			if tt.otherOf(got) != nil {
				t.Fatal("поле другого события должно быть nil при отсутствии свойства")
			}
		})
	}
}

func TestProjectPersonMultipleParentsPreserveOrder(t *testing.T) {
	// Порядок значений P152 должен сохраняться.
	requireLinkOrderPreserved(t, newPersonResource(t), ProjectPerson, uriPropHasParent,
		uriClassPerson, (*Person).Parents)
}

// TestProjectPersonMissingRelationships: отсутствующие P98i/P100i дают nil,
// отсутствующий P152 — инициализированный пустой срез, а не nil.
func TestProjectPersonMissingRelationships(t *testing.T) {
	person := newPersonResource(t)
	r := NewInMemoryResolver()

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	if got.BirthEvent() != nil {
		t.Fatal("birthEvent должен быть nil при отсутствии P98i")
	}
	if got.DeathEvent() != nil {
		t.Fatal("deathEvent должен быть nil при отсутствии P100i")
	}
	// Проверяется внутреннее поле: публичный геттер Parents() вернул бы
	// непустой срез даже при nil внутри Person.
	if got.parents == nil {
		t.Fatal("parents должен быть инициализированным пустым срезом при отсутствии P152")
	}
}

// TestProjectPersonLiteralInsteadOfLink проверяет, что Literal вместо ссылки
// в P98i/P152 — ошибка CodeInvalid: проекция не отбрасывает некорректное
// значение молча.
func TestProjectPersonLiteralInsteadOfLink(t *testing.T) {
	tests := []struct {
		name      string
		predicate semantic.URI
		literal   string
	}{
		{name: "P98i", predicate: uriPropWasBorn, literal: "1812"},
		{name: "P152", predicate: uriPropHasParent, literal: "Иван"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			person := newPersonResource(t)

			lit, err := semantic.NewLiteral(tt.literal, semantic.URI("xsd:string"), "")
			if err != nil {
				t.Fatalf("NewLiteral() вернул ошибку: %v", err)
			}
			if err := person.AddProp(tt.predicate, lit); err != nil {
				t.Fatalf("AddProp() вернул ошибку: %v", err)
			}

			r := NewInMemoryResolver()
			_, err = ProjectPerson(person, profile.Base(), r)
			requireCodeInvalid(t, err, "для Literal вместо ссылки в "+tt.name)
		})
	}
}

func TestProjectPersonInvalidInternalURIInP152(t *testing.T) {
	person := newPersonResource(t)

	// URI с некорректным UUID в качестве значения P152.
	if err := person.AddProp(uriPropHasParent,
		semantic.URI("urn:hdm:resource:not-a-uuid")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err := ProjectPerson(person, profile.Base(), r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для некорректной внутренней URI в P152, получено: %v", err)
	}
}

// TestProjectPersonMissingLinkedResourceForRelation проверяет, что ссылка на
// ресурс, не зарегистрированный в Resolver, в P98i/P152 — ошибка CodeNotFound.
func TestProjectPersonMissingLinkedResourceForRelation(t *testing.T) {
	tests := []struct {
		name        string
		predicate   semantic.URI
		targetClass semantic.URI
	}{
		{name: "P98i", predicate: uriPropWasBorn, targetClass: uriClassBirth},
		{name: "P152", predicate: uriPropHasParent, targetClass: uriClassPerson},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireMissingLinkedResource(t, newPersonResource(t), ProjectPerson, tt.predicate, tt.targetClass)
		})
	}
}

func TestProjectPersonNilResolvedResourceForRelation(t *testing.T) {
	person := newPersonResource(t)

	eventID := newTestID(t)
	if err := person.AddProp(uriPropWasBorn, semantic.NewURIRef(eventID)); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	_, err := ProjectPerson(person, profile.Base(), nilResourceResolver{})
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid при (nil, nil) от Resolver для связи, получено: %v", err)
	}
}

// TestProjectPersonWrongClassInRelation проверяет, что linked ресурс без
// ожидаемого класса в P98i/P152 — ошибка CodeInvalid.
func TestProjectPersonWrongClassInRelation(t *testing.T) {
	tests := []struct {
		name       string
		predicate  semantic.URI
		wrongClass semantic.URI
	}{
		// E5 Event вместо ожидаемого E67 Birth.
		{name: "P98i", predicate: uriPropWasBorn, wrongClass: uriClassEvent},
		// E74 Group вместо ожидаемого E21 Person.
		{name: "P152", predicate: uriPropHasParent, wrongClass: semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E74_Group")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			person := newPersonResource(t)

			wrong := newClassResource(t, tt.wrongClass)
			addLink(t, person, tt.predicate, wrong)

			r := NewInMemoryResolver()
			if err := r.Add(wrong); err != nil {
				t.Fatalf("Add() вернул ошибку: %v", err)
			}

			_, err := ProjectPerson(person, profile.Base(), r)
			requireCodeInvalid(t, err, "для linked ресурса без ожидаемого класса в "+tt.name)
		})
	}
}

func TestProjectPersonDoesNotModifySourceWithRelationships(t *testing.T) {
	person := newPersonResource(t)
	birth := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth"))
	parent := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person"))
	addLink(t, person, uriPropWasBorn, birth)
	addLink(t, person, uriPropHasParent, parent)

	r := NewInMemoryResolver()
	if err := r.Add(birth); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(parent); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	classesBefore := len(person.Classes())
	p98Before := len(person.Props(uriPropWasBorn))
	p152Before := len(person.Props(uriPropHasParent))

	if _, err := ProjectPerson(person, profile.Base(), r); err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}

	if len(person.Classes()) != classesBefore {
		t.Fatal("ProjectPerson изменил классы исходного Resource")
	}
	if len(person.Props(uriPropWasBorn)) != p98Before {
		t.Fatal("ProjectPerson изменил значения P98i исходного Resource")
	}
	if len(person.Props(uriPropHasParent)) != p152Before {
		t.Fatal("ProjectPerson изменил значения P152 исходного Resource")
	}
}

// TestProjectPersonMultipleValuesInSingleEventField: поле модели одиночное,
// поэтому несколько значений P98i/P100i — ошибка CodeInvalid,
// без неявного выбора и без молчаливого отбрасывания значений.
func TestProjectPersonMultipleValuesInSingleEventField(t *testing.T) {
	first := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth"))
	second := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth"))

	t.Run("P98i", func(t *testing.T) {
		person := newPersonResource(t)
		addLink(t, person, uriPropWasBorn, first)
		addLink(t, person, uriPropWasBorn, second)

		r := NewInMemoryResolver()
		if err := r.Add(first); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}
		if err := r.Add(second); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}

		_, err := ProjectPerson(person, profile.Base(), r)
		if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
			t.Fatalf("ожидался CodeInvalid для нескольких значений P98i, получено: %v", err)
		}
	})

	t.Run("P100i", func(t *testing.T) {
		third := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E69_Death"))
		fourth := newClassResource(t, semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E69_Death"))

		person := newPersonResource(t)
		addLink(t, person, uriPropDiedIn, third)
		addLink(t, person, uriPropDiedIn, fourth)

		r := NewInMemoryResolver()
		if err := r.Add(third); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}
		if err := r.Add(fourth); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}

		_, err := ProjectPerson(person, profile.Base(), r)
		if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
			t.Fatalf("ожидался CodeInvalid для нескольких значений P100i, получено: %v", err)
		}
	})
}

// TestProjectPersonUnknownPropertiesDoNotBlockProjection: неизвестные
// проектору свойства не блокируют успешную проекцию и остаются в исходном
// Resource (DEV-005 §6.5). Предикаты намеренно тестовые (urn:hdm:test:*),
// а не CRM: проверка направлена на толерантность проекции к свойствам вне
// минимальной проекции, а не на валидность CRM-классификации.
func TestProjectPersonUnknownPropertiesDoNotBlockProjection(t *testing.T) {
	unknownProp := semantic.URI("urn:hdm:test:UnknownProperty")
	unknownLink := semantic.URI("urn:hdm:test:UnknownLink")

	person := newPersonResource(t)
	appRes := newAppellationResource(t, true) // P190 "Иван"
	addP1(t, person, appRes)

	// Неизвестное свойство с Literal-значением и неизвестное свойство
	// с URI-значением: проектор их не читает и не разрешает.
	addStringProp(t, person, unknownProp, "заметка")
	if err := person.AddProp(unknownLink, semantic.URI("urn:hdm:test:UnknownTarget")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	if len(person.Props(unknownProp)) != 1 || len(person.Props(unknownLink)) != 1 {
		t.Fatal("фикстура: неизвестные свойства не добавлены в Resource")
	}

	r := NewInMemoryResolver()
	if err := r.Add(appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() не должен падать из-за неизвестных свойств: %v", err)
	}
	if got.ID() != person.ID() {
		t.Fatalf("ID проекции %v не совпадает с ID Resource %v", got.ID(), person.ID())
	}
	if len(got.Names()) != 1 || got.Names()[0].Value() != "Иван" {
		t.Fatalf("известные данные извлечены неверно при наличии неизвестных свойств: %+v", got.Names())
	}

	// Неизвестные свойства остаются в исходном Resource (DEV-005 §6.5).
	if len(person.Props(unknownProp)) != 1 || len(person.Props(unknownLink)) != 1 {
		t.Fatal("ProjectPerson должна оставить неизвестные свойства в исходном Resource")
	}
}
