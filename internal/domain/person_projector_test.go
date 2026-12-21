package domain

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// newPersonResource создаёт Resource с классом crm:E21Person.
func newPersonResource(t *testing.T) *semantic.Resource {
	t.Helper()
	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := res.AddClass(semantic.URI("crm:E21Person")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	return &res
}

// newAppellationResource создаёт Resource с классом crm:E41Appellation.
// Если addP190 — добавляет P190 с указанным Literal.
func newAppellationResource(t *testing.T, addP190 bool) *semantic.Resource {
	t.Helper()
	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := res.AddClass(semantic.URI("crm:E41Appellation")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	if addP190 {
		lit, err := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
		if err != nil {
			t.Fatalf("NewLiteral() вернул ошибку: %v", err)
		}
		if err := res.AddProp(semantic.URI("crm:P190_hasSymbolicContent"), lit); err != nil {
			t.Fatalf("AddProp() вернул ошибку: %v", err)
		}
	}
	return &res
}

// addP1 добавляет в person ссылку на appRes через P1.
func addP1(t *testing.T, person *semantic.Resource, appRes *semantic.Resource) {
	t.Helper()
	if err := person.AddProp(semantic.URI("crm:P1_isIdentifiedBy"),
		semantic.NewURIRef(appRes.ID())); err != nil {
		t.Fatalf("AddProp(P1) вернул ошибку: %v", err)
	}
}

func TestProjectPersonWithoutP1(t *testing.T) {
	person := newPersonResource(t)
	r := NewInMemoryResolver()

	got, err := ProjectPerson(person, r)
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

	got, err := ProjectPerson(person, r)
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
	if err := appRes.AddClass(semantic.URI("crm:E41Appellation")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	lit, err := semantic.NewLiteral("Napoléon", "", "fr")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}
	if err := appRes.AddProp(semantic.URI("crm:P190_hasSymbolicContent"), lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	addP1(t, person, &appRes)

	r := NewInMemoryResolver()
	if err := r.Add(&appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := ProjectPerson(person, r)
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

	got, err := ProjectPerson(person, r)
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

	got, err := ProjectPerson(person, r)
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

func TestProjectPersonNilResource(t *testing.T) {
	r := NewInMemoryResolver()

	_, err := ProjectPerson(nil, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для nil Resource, получено: %v", err)
	}
}

func TestProjectPersonNilResolver(t *testing.T) {
	person := newPersonResource(t)

	_, err := ProjectPerson(person, nil)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для nil Resolver, получено: %v", err)
	}
}

func TestProjectPersonZeroValueResource(t *testing.T) {
	r := NewInMemoryResolver()
	var person semantic.Resource // zero-value: ID нулевой

	_, err := ProjectPerson(&person, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для zero-value Resource, получено: %v", err)
	}
}

func TestProjectPersonWrongClass(t *testing.T) {
	event, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := event.AddClass(semantic.URI("crm:E5Event")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err = ProjectPerson(&event, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для Resource без класса crm:E21Person, получено: %v", err)
	}
}

func TestProjectPersonLiteralInP1(t *testing.T) {
	person := newPersonResource(t)

	lit, err := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}
	if err := person.AddProp(semantic.URI("crm:P1_isIdentifiedBy"), lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err = ProjectPerson(person, r)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для Literal вместо ссылки в P1, получено: %v", err)
	}
}

func TestProjectPersonInvalidInternalURI(t *testing.T) {
	person := newPersonResource(t)

	// URI с некорректным UUID в качестве значения P1.
	if err := person.AddProp(semantic.URI("crm:P1_isIdentifiedBy"),
		semantic.URI("urn:hdm:resource:not-a-uuid")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	r := NewInMemoryResolver()
	_, err := ProjectPerson(person, r)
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
	_, err = ProjectPerson(person, r)
	if !domainerrors.IsCode(err, domainerrors.CodeNotFound) {
		t.Fatalf("ожидался CodeNotFound для отсутствующего linked ресурса, получено: %v", err)
	}
}

func TestProjectPersonWrongLinkedClass(t *testing.T) {
	person := newPersonResource(t)

	// Linked ресурс без класса crm:E41Appellation.
	wrong, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := wrong.AddClass(semantic.URI("crm:E74Group")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	addP1(t, person, &wrong)

	r := NewInMemoryResolver()
	if err := r.Add(&wrong); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	_, err = ProjectPerson(person, r)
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
	if err := appRes.AddClass(semantic.URI("crm:E41Appellation")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	// P190 с URI вместо ожидаемого Literal.
	if err := appRes.AddProp(semantic.URI("crm:P190_hasSymbolicContent"),
		semantic.URI("urn:hdm:resource:some-value")); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	addP1(t, person, &appRes)

	r := NewInMemoryResolver()
	if err := r.Add(&appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	_, err = ProjectPerson(person, r)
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
	propsBefore := len(person.Props(semantic.URI("crm:P1_isIdentifiedBy")))

	if _, err := ProjectPerson(person, r); err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}

	if len(person.Classes()) != classesBefore {
		t.Fatal("ProjectPerson изменил классы исходного Resource")
	}
	if len(person.Props(semantic.URI("crm:P1_isIdentifiedBy"))) != propsBefore {
		t.Fatal("ProjectPerson изменил значения P1 исходного Resource")
	}
}

// Review Fix 002: при отсутствии P1 names должны быть инициализированным
// пустым срезом, а не nil.
func TestProjectPersonEmptyNamesNotNil(t *testing.T) {
	person := newPersonResource(t)
	r := NewInMemoryResolver()

	got, err := ProjectPerson(person, r)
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
	return nil, nil
}

func TestProjectPersonNilResolvedResource(t *testing.T) {
	person := newPersonResource(t)

	appID := newTestID(t)
	if err := person.AddProp(semantic.URI("crm:P1_isIdentifiedBy"),
		semantic.NewURIRef(appID)); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	_, err := ProjectPerson(person, nilResourceResolver{})
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid при (nil, nil) от Resolver, получено: %v", err)
	}
}
