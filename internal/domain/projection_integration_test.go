package domain

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// Интеграционные тесты совместной работы ProjectPerson и ProjectEvent
// на одном связанном графе semantic.Resource (DEV-005, итерация 6).
//
// В отличие от unit-тестов, проверяющих свойства проекторов по отдельности,
// здесь строится связанный набор ресурсов, в котором один и тот же Resource
// Birth участвует в двух проекциях одновременно: Person ссылается на него
// через P98i "was born", а сам Birth ссылается на Person через P11
// "had participant" и проектируется как самостоятельное событие E5.

// linkedGraph — связанный набор ресурсов для интеграционного сценария.
type linkedGraph struct {
	person      *semantic.Resource // E21 Person
	appellation *semantic.Resource // E41 Appellation (P190 "Иван")
	birth       *semantic.Resource // E67 Birth + E5 Event
	typeRes     *semantic.Resource // E55 Type
	timeSpan    *semantic.Resource // E52 Time-Span (P79/P80)
	resolver    *InMemoryResolver
}

// newLinkedGraph создаёт связанный набор ресурсов и регистрирует все
// связанные ресурсы в одном InMemoryResolver:
//
//	Person (E21 + E39 Actor) --P1--> Appellation (E41, P190 "Иван")
//	Person --P98i--> Birth (E67 Birth + E5 Event)
//	Birth --P11--> Person (участник)
//	Birth --P2--> Type (E55)
//	Birth --P4--> Time-Span (E52, P79 "1812", P80 "октябрь 1812")
//
// Ресурсы получают дополнительные классы явно: модель не выполняет вывод
// подклассов CRM (DEV-005 §6.4.1). Поэтому Birth удовлетворяет проверкам
// классов обоих проекторов (E67 Birth для ProjectPerson и E5 Event для
// ProjectEvent), а Person как участник P11 дополнительно имеет класс
// E39 Actor, требуемый ProjectEvent.
func newLinkedGraph(t *testing.T) *linkedGraph {
	t.Helper()

	person := newPersonResource(t)
	// Person — участник события P11, поэтому явно объявляется и как E39 Actor
	// (проверка подклассов E21 → E39 не выполняется, DEV-005 §6.4.1).
	if err := person.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor")); err != nil {
		t.Fatalf("AddClass(E39_Actor) вернул ошибку: %v", err)
	}
	appellation := newAppellationResource(t, true)
	typeRes := newClassResource(t, uriClassType)
	timeSpan := newTimeSpanResource(t, "1812", "октябрь 1812")

	birthRes, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := birthRes.AddClass(uriClassBirth); err != nil {
		t.Fatalf("AddClass(%s) вернул ошибку: %v", uriClassBirth, err)
	}
	if err := birthRes.AddClass(uriClassEvent); err != nil {
		t.Fatalf("AddClass(%s) вернул ошибку: %v", uriClassEvent, err)
	}
	birth := &birthRes

	addLink(t, person, uriPropIsIdentifiedBy, appellation) // P1
	addLink(t, person, uriPropWasBorn, birth)              // P98i
	addLink(t, birth, uriPropHadParticipant, person)       // P11
	addLink(t, birth, uriPropHasType, typeRes)             // P2
	addLink(t, birth, uriPropHasTimeSpan, timeSpan)        // P4

	resolver := NewInMemoryResolver()
	for _, res := range []*semantic.Resource{person, appellation, birth, typeRes, timeSpan} {
		if err := resolver.Add(res); err != nil {
			t.Fatalf("Add() вернул ошибку: %v", err)
		}
	}

	return &linkedGraph{
		person:      person,
		appellation: appellation,
		birth:       birth,
		typeRes:     typeRes,
		timeSpan:    timeSpan,
		resolver:    resolver,
	}
}

// resourceState фиксирует наблюдаемое состояние Resource: ID, список классов
// и значения указанных свойств. Используется для проверки неизменности
// исходных ресурсов.
func resourceState(res *semantic.Resource, predicates ...semantic.URI) string {
	var b strings.Builder
	b.WriteString(res.ID().String())
	for _, c := range res.Classes() {
		b.WriteString(" +" + string(c))
	}
	for _, p := range predicates {
		for _, term := range res.Props(p) {
			b.WriteString(" " + string(p) + "=" + termState(term))
		}
	}
	return b.String()
}

// termState представляет Term в строковом виде для сравнения состояний.
func termState(term semantic.Term) string {
	switch v := term.(type) {
	case semantic.URI:
		return string(v)
	case semantic.Literal:
		return fmt.Sprintf("literal(%q, %q, %q)", v.Value(), v.Datatype(), v.Language())
	default:
		return fmt.Sprintf("%T", term)
	}
}

// graphState фиксирует состояние всех ресурсов графа.
func graphState(g *linkedGraph) string {
	return strings.Join([]string{
		resourceState(g.person, uriPropIsIdentifiedBy, uriPropWasBorn,
			uriPropDiedIn, uriPropHasParent),
		resourceState(g.appellation, uriPropSymbolicContent),
		resourceState(g.birth, uriPropHadParticipant, uriPropHasType, uriPropHasTimeSpan),
		resourceState(g.typeRes),
		resourceState(g.timeSpan, uriPropBeginningIsQualifiedBy, uriPropEndIsQualifiedBy),
	}, "\n")
}

// requirePersonProjection проверяет проекцию Person на связанном графе
// (Проверка 1): ID, имя и ссылку на Birth. Возвращает ссылку на Birth.
func requirePersonProjection(t *testing.T, g *linkedGraph, personProj *Person) *EventRef {
	t.Helper()

	if personProj.ID() != g.person.ID() {
		t.Fatalf("ID проекции Person %v не совпадает с ID исходного Resource %v",
			personProj.ID(), g.person.ID())
	}
	names := personProj.Names()
	if len(names) != 1 {
		t.Fatalf("ожидалось 1 имя, получено %d", len(names))
	}
	if names[0].ID() != g.appellation.ID() {
		t.Fatalf("ID Appellation %v не совпадает с ID linked Resource %v",
			names[0].ID(), g.appellation.ID())
	}
	if names[0].Value() != "Иван" {
		t.Fatalf("значение имени %q не совпадает с ожидаемым", names[0].Value())
	}
	birthRef := personProj.BirthEvent()
	if birthRef == nil {
		t.Fatal("ожидалась ссылка на событие рождения, получен nil")
	}
	if birthRef.ID() != g.birth.ID() {
		t.Fatalf("ID ссылки на Birth %v не совпадает с ID Resource %v",
			birthRef.ID(), g.birth.ID())
	}
	return birthRef
}

// requireEventProjection проверяет проекцию Event на связанном графе
// (Проверки 2, 4, 5): ID, участник, тип и временной диапазон.
func requireEventProjection(t *testing.T, g *linkedGraph, eventProj *Event) {
	t.Helper()

	if eventProj.ID() != g.birth.ID() {
		t.Fatalf("ID проекции Event %v не совпадает с ID Resource Birth %v",
			eventProj.ID(), g.birth.ID())
	}

	// Проверка 4: участник события — исходный Person.
	participants := eventProj.Participants()
	if len(participants) != 1 {
		t.Fatalf("ожидался 1 участник, получено %d", len(participants))
	}
	if participants[0].ID() != g.person.ID() {
		t.Fatalf("ID участника %v не совпадает с ID исходного Person %v",
			participants[0].ID(), g.person.ID())
	}

	// Проверка 5: тип события и временной диапазон извлечены корректно.
	types := eventProj.Types()
	if len(types) != 1 {
		t.Fatalf("ожидался 1 тип, получено %d", len(types))
	}
	if types[0] != semantic.NewURIRef(g.typeRes.ID()) {
		t.Fatalf("тип %v не совпадает со ссылкой на Type Resource %v",
			types[0], semantic.NewURIRef(g.typeRes.ID()))
	}
	ts := eventProj.TimeSpan()
	if ts == nil {
		t.Fatal("ожидался временной диапазон, получен nil")
	}
	if ts.ID() != g.timeSpan.ID() {
		t.Fatalf("ID TimeSpan %v не совпадает с ID linked Resource %v",
			ts.ID(), g.timeSpan.ID())
	}
	if ts.BeginQualification() != "1812" || ts.EndQualification() != "октябрь 1812" {
		t.Fatalf("квалификации границ прочитаны неверно: %q/%q",
			ts.BeginQualification(), ts.EndQualification())
	}
}

// TestIntegrationPersonAndEventOnLinkedGraph проверяет совместную работу
// ProjectPerson и ProjectEvent на одном связанном графе (DEV-005, итерация 6):
// один и тот же ресурс Birth проектируется как событие рождения Person
// (ссылка по P98i) и как самостоятельное событие E5.
func TestIntegrationPersonAndEventOnLinkedGraph(t *testing.T) {
	g := newLinkedGraph(t)

	// Проверка 6 (часть 1): фиксируем состояние исходных ресурсов до проекций.
	before := graphState(g)

	// Проверка 1: ProjectPerson извлекает Person, имя и ссылку на Birth.
	personProj, err := ProjectPerson(g.person, profile.Base(), g.resolver)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	birthRef := requirePersonProjection(t, g, personProj)

	// Проверка 2: ProjectEvent извлекает тот же Birth как Event.
	eventProj, err := ProjectEvent(g.birth, profile.Base(), g.resolver)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}

	// Проверка 3: ID события рождения Person совпадает с ID проекции Event.
	if birthRef.ID() != eventProj.ID() {
		t.Fatalf("ID ссылки Person.BirthEvent %v не совпадает с ID проекции Event %v",
			birthRef.ID(), eventProj.ID())
	}

	// Проверки 4 и 5: участник, тип и временной диапазон события.
	requireEventProjection(t, g, eventProj)

	// Проверка 6: проекции не изменили исходные ресурсы.
	if after := graphState(g); after != before {
		t.Fatalf("проекции изменили исходные ресурсы:\nдо:\n%s\nпосле:\n%s", before, after)
	}
}

// mutateGraphAfterProjection изменяет исходные ресурсы графа после проекций:
// Person получает дополнительный класс и вторую appellation (P1);
// Birth — второго участника (P11) и второй тип (P2);
// Time-Span — второе значение P79.
//
// Дополнительный класс Person — намеренно тестовый URI, а не класс CRM:
// проверка направлена на неизменность проекций при мутации исходного
// Resource, а не на валидность CRM-классификации.
func mutateGraphAfterProjection(t *testing.T, g *linkedGraph) {
	t.Helper()

	if err := g.person.AddClass(semantic.URI("urn:hdm:test:AdditionalClass")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}

	extraApp := newClassResource(t, uriClassAppellation)
	addStringProp(t, extraApp, uriPropSymbolicContent, "Пётр")
	addLink(t, g.person, uriPropIsIdentifiedBy, extraApp)

	extraParticipant := newPersonResource(t)
	// Как и исходный Person, дополнительный участник P11 объявляется и как E39 Actor.
	if err := extraParticipant.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor")); err != nil {
		t.Fatalf("AddClass(E39_Actor) вернул ошибку: %v", err)
	}
	addLink(t, g.birth, uriPropHadParticipant, extraParticipant)

	extraType := newClassResource(t, uriClassType)
	addLink(t, g.birth, uriPropHasType, extraType)

	addStringProp(t, g.timeSpan, uriPropBeginningIsQualifiedBy, "весна 1812")

	// Регистрация новых ресурсов в Resolver не требуется: проекции уже
	// построены, повторная проекция в этом тесте не выполняется.
}

// requirePersonSnapshot проверяет, что снимок Person не изменился
// после мутации исходных ресурсов.
func requirePersonSnapshot(t *testing.T, g *linkedGraph, personProj *Person) {
	t.Helper()

	names := personProj.Names()
	if len(names) != 1 {
		t.Fatalf("ожидалось 1 имя после изменения исходных ресурсов, получено %d", len(names))
	}
	if names[0].ID() != g.appellation.ID() || names[0].Value() != "Иван" {
		t.Fatalf("имя изменилось после изменения исходных ресурсов: ID %v, значение %q",
			names[0].ID(), names[0].Value())
	}
	birthRef := personProj.BirthEvent()
	if birthRef == nil || birthRef.ID() != g.birth.ID() {
		t.Fatal("ссылка на событие рождения изменилась после изменения исходных ресурсов")
	}
}

// requireEventSnapshot проверяет, что снимок Event не изменился
// после мутации исходных ресурсов.
func requireEventSnapshot(t *testing.T, g *linkedGraph, eventProj *Event) {
	t.Helper()

	types := eventProj.Types()
	if len(types) != 1 {
		t.Fatalf("ожидался 1 тип после изменения исходных ресурсов, получено %d", len(types))
	}
	if types[0] != semantic.NewURIRef(g.typeRes.ID()) {
		t.Fatalf("тип изменился после изменения исходных ресурсов: %v", types[0])
	}
	ts := eventProj.TimeSpan()
	if ts == nil {
		t.Fatal("ожидался временной диапазон после изменения исходных ресурсов, получен nil")
	}
	if ts.BeginQualification() != "1812" || ts.EndQualification() != "октябрь 1812" {
		t.Fatalf("квалификации границ изменились после изменения исходных ресурсов: %q/%q",
			ts.BeginQualification(), ts.EndQualification())
	}
	participants := eventProj.Participants()
	if len(participants) != 1 {
		t.Fatalf("ожидался 1 участник после изменения исходных ресурсов, получено %d", len(participants))
	}
	if participants[0].ID() != g.person.ID() {
		t.Fatalf("участник изменился после изменения исходных ресурсов: %v", participants[0].ID())
	}
}

// TestIntegrationSnapshotSemantics проверяет, что изменение исходных ресурсов
// после проекции не влияет на уже созданные проекции: Person и Event —
// иммутабельные снимки состояния Resource на момент проекции (DEV-005 §3.1, §3.2).
func TestIntegrationSnapshotSemantics(t *testing.T) {
	g := newLinkedGraph(t)

	personProj, err := ProjectPerson(g.person, profile.Base(), g.resolver)
	if err != nil {
		t.Fatalf("ProjectPerson() вернул ошибку: %v", err)
	}
	eventProj, err := ProjectEvent(g.birth, profile.Base(), g.resolver)
	if err != nil {
		t.Fatalf("ProjectEvent() вернул ошибку: %v", err)
	}

	// Изменяем исходные ресурсы после проекций.
	mutateGraphAfterProjection(t, g)

	// Снимки Person и Event не должны измениться.
	requirePersonSnapshot(t, g, personProj)
	requireEventSnapshot(t, g, eventProj)
}
