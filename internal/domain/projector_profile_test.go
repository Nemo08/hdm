package domain

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// Тесты интеграции Semantic Support Profile с проекторами
// (DEV-006 §8.2, сценарии T9–T12; интеграция B1, ревью 001).
//
// Проверка профиля выполняется проектором после проверки входных данных
// (HasClass) и до создания проекции (§7.1): если уровень поддержки класса
// ниже SupportReadOnly (класс отсутствует в профиле или записан как
// SupportOpaque), возвращается ошибка CodeUnsupported (§7.3).

// mustProfile создаёт Profile из записей; тест падает, если New вернул ошибку.
func mustProfile(t *testing.T, entries ...profile.Entry) profile.Profile {
	t.Helper()
	p, err := profile.New(entries...)
	if err != nil {
		t.Fatalf("profile.New() вернул ошибку: %v", err)
	}
	return p
}

// TestProjectionWithBaseProfile (T9): проекторы с profile.Base() сохраняют
// поведение DEV-005 — проекция создаётся и её содержимое извлекается.
// Полное поведение DEV-005 покрыто существующими тестами проекторов,
// обновлёнными до новой сигнатуры и передающими profile.Base().
func TestProjectionWithBaseProfile(t *testing.T) {
	person := newPersonResource(t)
	appRes := newAppellationResource(t, true)
	addP1(t, person, appRes)

	r := NewInMemoryResolver()
	if err := r.Add(appRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	personProj, err := ProjectPerson(person, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	if personProj.ID() != person.ID() {
		t.Fatalf("ID проекции Person %v не совпадает с ID Resource %v", personProj.ID(), person.ID())
	}
	if len(personProj.Names()) != 1 || personProj.Names()[0].Value() != "Иван" {
		t.Fatalf("имя не извлечено при базовом профиле: %+v", personProj.Names())
	}

	event := newEventResource(t)
	typeRes := newClassResource(t, uriClassType)
	addLink(t, event, uriPropHasType, typeRes)
	if err := r.Add(typeRes); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	eventProj, err := ProjectEvent(event, profile.Base(), r)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}
	if eventProj.ID() != event.ID() {
		t.Fatalf("ID проекции Event %v не совпадает с ID Resource %v", eventProj.ID(), event.ID())
	}
	types := eventProj.Types()
	if len(types) != 1 || types[0] != semantic.NewURIRef(typeRes.ID()) {
		t.Fatalf("тип не извлечён при базовом профиле: %v", types)
	}
}

// requireUnsupportedProfileVariants проверяет, что проектор возвращает
// CodeUnsupported и не создаёт проекцию для всех Profile-вариантов
// с недостаточным уровнем поддержки класса: нет записи класса
// (поддерживается другой класс), запись с SupportOpaque и нулевой Profile.
// Ограничение comparable позволяет сравнить результат проекции
// с нулевым значением типа (nil для *Person / *Event).
func requireUnsupportedProfileVariants[T comparable](
	t *testing.T,
	resource *semantic.Resource,
	class, otherClass semantic.URI,
	projector func(*semantic.Resource, profile.Profile, Resolver) (T, error),
) {
	t.Helper()

	variants := []struct {
		name string
		p    profile.Profile
	}{
		{
			name: "нет записи класса, поддерживается другой класс",
			p:    mustProfile(t, profile.Entry{ClassURI: otherClass, Level: profile.SupportReadOnly}),
		},
		{
			name: "запись класса с SupportOpaque",
			p:    mustProfile(t, profile.Entry{ClassURI: class, Level: profile.SupportOpaque}),
		},
		{
			name: "нулевой Profile",
			p:    profile.Profile{},
		},
	}

	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			var noProjection T
			r := NewInMemoryResolver()
			got, err := projector(resource, v.p, r)
			if !domainerrors.IsCode(err, domainerrors.CodeUnsupported) {
				t.Fatalf("ожидался CodeUnsupported, получено: %v", err)
			}
			if got != noProjection {
				t.Fatal("проекция не должна создаваться для неподдерживаемого класса")
			}
		})
	}
}

// TestProjectPersonUnsupportedByProfile (T10): Profile без записи E21_Person
// или с E21_Person = SupportOpaque — ProjectPerson возвращает ошибку
// CodeUnsupported; проекция не создаётся. Сам Resource валиден:
// класс E21_Person в нём присутствует (§7.1, правило 2).
func TestProjectPersonUnsupportedByProfile(t *testing.T) {
	requireUnsupportedProfileVariants(t, newPersonResource(t), uriClassPerson, uriClassEvent, ProjectPerson)
}

// TestProjectEventUnsupportedByProfile (T11): то же для ProjectEvent / E5_Event.
func TestProjectEventUnsupportedByProfile(t *testing.T) {
	requireUnsupportedProfileVariants(t, newEventResource(t), uriClassEvent, uriClassPerson, ProjectEvent)
}

// requireProfileCheckKeepsResource проверяет, что ни успешная проекция,
// ни ошибка CodeUnsupported не изменяют Resource: содержимое
// (классы и значения указанных свойств) до и после совпадает.
// linked ресурсы регистрируются в Resolver для успешной проекции.
func requireProfileCheckKeepsResource[T any](
	t *testing.T,
	resource *semantic.Resource,
	predicates []semantic.URI,
	projector func(*semantic.Resource, profile.Profile, Resolver) (T, error),
	linked ...*semantic.Resource,
) {
	t.Helper()

	r := NewInMemoryResolver()
	for _, res := range linked {
		if err := r.Add(res); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}
	}

	before := resourceState(resource, predicates...)

	if _, err := projector(resource, profile.Base(), r); err != nil {
		t.Fatalf("проектор вернул ошибку: %v", err)
	}
	if after := resourceState(resource, predicates...); after != before {
		t.Fatalf("проекция изменила Resource:\nдо:\n%s\nпосле:\n%s", before, after)
	}

	// Нулевой Profile: класс отсутствует в профиле — ожидаем CodeUnsupported.
	if _, err := projector(resource, mustProfile(t), r); !domainerrors.IsCode(err, domainerrors.CodeUnsupported) {
		t.Fatalf("ожидался CodeUnsupported, получено: %v", err)
	}
	if after := resourceState(resource, predicates...); after != before {
		t.Fatalf("проверка профиля изменила Resource:\nдо:\n%s\nпосле:\n%s", before, after)
	}
}

// TestProfileCheckDoesNotModifyResource (T12): содержимое Resource
// (classes, props) до и после проверки профиля совпадает — для обоих
// проекторов и обоих исходов (успешная проекция / CodeUnsupported).
func TestProfileCheckDoesNotModifyResource(t *testing.T) {
	person := newPersonResource(t)
	appRes := newAppellationResource(t, true)
	addP1(t, person, appRes)
	requireProfileCheckKeepsResource(t, person,
		[]semantic.URI{uriPropIsIdentifiedBy, uriPropWasBorn, uriPropDiedIn, uriPropHasParent},
		ProjectPerson, appRes)

	event := newEventResource(t)
	typeRes := newClassResource(t, uriClassType)
	addLink(t, event, uriPropHasType, typeRes)
	requireProfileCheckKeepsResource(t, event,
		[]semantic.URI{uriPropHasType, uriPropHasTimeSpan, uriPropHadParticipant},
		ProjectEvent, typeRes)
}
