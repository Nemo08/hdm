package domain

import (
	"strings"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// CRM URI, используемые проекцией Person (DEV-005 §4.1, §5.1).
// Канонический формат URI — официальные URI CIDOC CRM 7.1.3 (ADR-0001).
const (
	uriClassPerson         = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")
	uriClassAppellation    = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation")
	uriClassBirth          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth")
	uriClassDeath          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E69_Death")
	uriPropIsIdentifiedBy  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")
	uriPropSymbolicContent = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content")
	uriPropWasBorn         = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98i_was_born")
	uriPropDiedIn          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100i_died_in")
	uriPropHasParent       = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P152_has_parent")

	uriInternalRefPrefix = "urn:hdm:resource:"
)

// ProjectPerson извлекает Person (E21) из semantic.Resource (DEV-005 §4.1).
//
// Поведение:
//   - ID проекции совпадает с ID исходного Resource;
//   - P1 "is identified by" извлекает linked E41 Appellation через Resolver
//     в исходном порядке значений (см. extractAppellations);
//   - P98i "was born" и P100i "died in" извлекаются как одиночные ссылки
//     на linked E67 Birth и E69 Death (см. extractEventRef);
//   - P152 "has parent" извлекает все ссылки на linked E21 Person
//     в исходном порядке значений (см. extractPersonRefs);
//   - исходные Resources не изменяются;
//   - рекурсивная проекция связанных ресурсов не выполняется.
//
// Проверка профиля (DEV-006 §7.1, интеграция B1): перед созданием проекции
// проверяется уровень поддержки класса E21_Person в переданном Profile.
// Если уровень ниже SupportReadOnly (класс отсутствует в профиле или записан
// как SupportOpaque), проекция не создаётся и возвращается ошибка
// CodeUnsupported (§7.3). Проверка выполняется после проверки входных данных
// (HasClass): профиль описывает возможности прикладного слоя, а не
// валидность Resource; Profile не модифицируется.
func ProjectPerson(r *semantic.Resource, p profile.Profile, resolver Resolver) (*Person, error) {
	if r == nil {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectPerson: Resource не может быть nil")
	}
	if resolver == nil {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectPerson: Resolver не может быть nil")
	}
	if r.ID().IsZero() {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectPerson: Resource не имеет валидного ID")
	}
	if !r.HasClass(uriClassPerson) {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectPerson: Resource не имеет класс E21_Person")
	}
	if !p.IsSupported(uriClassPerson) {
		return nil, domainerrors.Newf(domainerrors.CodeUnsupported,
			"domain: ProjectPerson: конструкция %s не поддерживается прикладным слоем", uriClassPerson)
	}

	names, err := extractAppellations(r, resolver)
	if err != nil {
		return nil, err
	}

	birthEvent, err := extractEventRef(r, uriPropWasBorn, uriClassBirth, resolver)
	if err != nil {
		return nil, err
	}

	deathEvent, err := extractEventRef(r, uriPropDiedIn, uriClassDeath, resolver)
	if err != nil {
		return nil, err
	}

	parents, err := extractPersonRefs(r, uriPropHasParent, resolver)
	if err != nil {
		return nil, err
	}

	return &Person{
		id:         r.ID(),
		names:      names,
		birthEvent: birthEvent,
		deathEvent: deathEvent,
		parents:    parents,
	}, nil
}

// extractAppellations извлекает P1 "is identified by" как []Appellation.
// Требует Resolver для разрешения linked E41 Resources (DEV-005 §4.3).
//
// Каждое значение P1 должно быть внутренней ссылкой HDM на E41 Appellation.
// Значение имени извлекается через P190 у разрешённого Resource;
// при отсутствии P190 строковые поля Appellation остаются пустыми.
func extractAppellations(r *semantic.Resource, resolver Resolver) ([]Appellation, error) {
	terms := r.Props(uriPropIsIdentifiedBy)
	if len(terms) == 0 {
		// P1 отсутствует: возвращаем инициализированный пустой срез, не nil.
		return []Appellation{}, nil
	}

	result := make([]Appellation, 0, len(terms))
	for _, term := range terms {
		appRes, err := resolveLinkedResource("ProjectPerson", term, resolver, uriClassAppellation, uriPropIsIdentifiedBy)
		if err != nil {
			return nil, err
		}

		app, err := projectAppellation(appRes)
		if err != nil {
			return nil, err
		}
		result = append(result, app)
	}

	return result, nil
}

// extractEventRef извлекает ссылку на событие (P98i "was born" или
// P100i "died in") как *EventRef (DEV-005 §4.3). Требует Resolver для
// разрешения linked Resource и проверки ожидаемого класса (E67 Birth
// или E69 Death).
//
// При отсутствии свойства возвращает nil. Поле модели проекции одиночное:
// при нескольких значениях свойства возвращается CodeInvalid — молчаливый
// выбор первого значения и отбрасывание дополнительных значений не допускаются.
func extractEventRef(r *semantic.Resource, predicate semantic.URI, expectedClass semantic.URI,
	resolver Resolver,
) (*EventRef, error) {
	terms := r.Props(predicate)
	if len(terms) == 0 {
		// Отсутствие свойства не является ошибкой: поле проекции
		// EventRef одиночное и остаётся nil (DEV-005 §4.3).
		return nil, nil //nolint:nilnil // отсутствие свойства — штатная семантика поля проекции
	}
	if len(terms) > 1 {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectPerson: свойство %s имеет несколько значений, "+
				"поле проекции одиночного EventRef не допускает неявного выбора", predicate)
	}

	linked, err := resolveLinkedResource("ProjectPerson", terms[0], resolver, expectedClass, predicate)
	if err != nil {
		return nil, err
	}
	return &EventRef{id: linked.ID()}, nil
}

// extractPersonRefs извлекает все ссылки на родителей (P152 "has parent")
// как []PersonRef в исходном порядке значений свойства (DEV-005 §4.3).
// Требует Resolver для разрешения linked E21 Resources.
//
// При отсутствии свойства возвращает инициализированный пустой срез, не nil.
func extractPersonRefs(r *semantic.Resource, predicate semantic.URI, resolver Resolver) ([]PersonRef, error) {
	return extractRefs("ProjectPerson", r, predicate, uriClassPerson, resolver,
		func(id identity.ID) PersonRef { return PersonRef{id: id} })
}

// extractRefs извлекает все значения свойства predicate как ссылки на linked
// ресурсы ожидаемого класса, сохраняя исходный порядок значений (DEV-005 §4.3).
// Требует Resolver для разрешения linked Resources и проверки их классов
// (см. resolveLinkedResource).
//
// newRef строит ссылку заданного типа из ID разрешённого ресурса.
// При отсутствии свойства возвращается инициализированный пустой срез, не nil.
func extractRefs[T any](projector string, r *semantic.Resource, predicate, expectedClass semantic.URI,
	resolver Resolver, newRef func(identity.ID) T,
) ([]T, error) {
	terms := r.Props(predicate)
	result := make([]T, 0, len(terms))
	for _, term := range terms {
		linked, err := resolveLinkedResource(projector, term, resolver, expectedClass, predicate)
		if err != nil {
			return nil, err
		}
		result = append(result, newRef(linked.ID()))
	}
	return result, nil
}

// resolveLinkedResource проверяет term как внутреннюю ссылку HDM, разрешает
// её через Resolver и проверяет, что linked Resource имеет ожидаемый класс
// (DEV-005 §6.4.1). Возвращает linked Resource.
//
// projector — имя проектора-вызывающего (ProjectPerson или ProjectEvent),
// используется в сообщениях об ошибках.
//
// Ошибки:
//   - term не semantic.URI или некорректная внутренняя ссылка → CodeInvalid;
//   - ошибка Resolver сохраняется как есть (CodeNotFound для отсутствующего ресурса);
//   - Resolver вернул (nil, nil) → CodeInvalid;
//   - linked Resource без ожидаемого класса → CodeInvalid.
func resolveLinkedResource(projector string, term semantic.Term, resolver Resolver,
	expectedClass semantic.URI, predicate semantic.URI,
) (*semantic.Resource, error) {
	ref, ok := term.(semantic.URI)
	if !ok {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: %s: значение %s должно быть semantic.URI, получен %T", projector, predicate, term)
	}
	if !semantic.IsInternalRef(ref) {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: %s: значение %s %s не является корректной внутренней ссылкой HDM", projector, predicate, ref)
	}

	refID, err := internalRefID(projector, ref)
	if err != nil {
		return nil, err
	}

	linked, err := resolver.Resolve(refID)
	if err != nil {
		// Ошибка Resolver сохраняется как есть (CodeNotFound для отсутствующего ресурса).
		return nil, err
	}
	if linked == nil {
		// Защита от некорректной реализации Resolver: (nil, nil) недопустим.
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: %s: Resolver вернул nil Resource без ошибки для ссылки %s", projector, ref)
	}
	if !linked.HasClass(expectedClass) {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: %s: linked ресурс %s не имеет класс %s", projector, ref, expectedClass)
	}

	return linked, nil
}

// projectAppellation строит Appellation из разрешённого E41 Resource.
// Значение извлекается из первого значения P190 "has symbolic content" (Literal).
// При отсутствии P190 значение не выдумывается — строковые поля остаются пустыми.
func projectAppellation(appRes *semantic.Resource) (Appellation, error) {
	app := Appellation{id: appRes.ID()}

	terms := appRes.Props(uriPropSymbolicContent)
	if len(terms) == 0 {
		return app, nil
	}

	lit, ok := terms[0].(semantic.Literal)
	if !ok {
		return Appellation{}, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectPerson: первое значение P190 должно быть semantic.Literal, получен %T", terms[0])
	}

	app.value = lit.Value()
	app.datatype = lit.Datatype()
	app.language = lit.Language()
	return app, nil
}

// internalRefID извлекает identity.ID из внутренней ссылки HDM вида
// urn:hdm:resource:<uuidv7>. Вызов должен выполняться после проверки
// semantic.IsInternalRef; повторная проверка формата оставлена для защиты
// от расхождения форматов в будущем.
//
// projector — имя проектора-вызывающего, используется в сообщении об ошибке.
func internalRefID(projector string, ref semantic.URI) (identity.ID, error) {
	id, err := identity.Parse(strings.TrimPrefix(string(ref), uriInternalRefPrefix))
	if err != nil {
		return identity.ID{}, domainerrors.Wrap(err, domainerrors.CodeInvalid,
			"domain: "+projector+": некорректная внутренняя ссылка "+string(ref))
	}
	return id, nil
}
