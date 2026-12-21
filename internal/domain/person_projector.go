package domain

import (
	"strings"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// CRM URI, используемые проекцией Person (DEV-005 §4.1, §5.1).
const (
	uriClassPerson         = semantic.URI("crm:E21Person")
	uriClassAppellation    = semantic.URI("crm:E41Appellation")
	uriClassBirth          = semantic.URI("crm:E67Birth")
	uriClassDeath          = semantic.URI("crm:E69Death")
	uriPropIsIdentifiedBy  = semantic.URI("crm:P1_isIdentifiedBy")
	uriPropSymbolicContent = semantic.URI("crm:P190_hasSymbolicContent")
	uriPropWasBorn         = semantic.URI("crm:P98i_was_born")
	uriPropDiedIn          = semantic.URI("crm:P100i_died_in")
	uriPropHasParent       = semantic.URI("crm:P152_has_parent")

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
func ProjectPerson(r *semantic.Resource, resolver Resolver) (*Person, error) {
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
			"domain: ProjectPerson: Resource не имеет класс crm:E21Person")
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
		appRes, err := resolveLinkedResource(term, resolver, uriClassAppellation, uriPropIsIdentifiedBy)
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
		return nil, nil
	}
	if len(terms) > 1 {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectPerson: свойство %s имеет несколько значений, "+
				"поле проекции одиночного EventRef не допускает неявного выбора", predicate)
	}

	linked, err := resolveLinkedResource(terms[0], resolver, expectedClass, predicate)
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
	terms := r.Props(predicate)
	if len(terms) == 0 {
		return []PersonRef{}, nil
	}

	result := make([]PersonRef, 0, len(terms))
	for _, term := range terms {
		linked, err := resolveLinkedResource(term, resolver, uriClassPerson, predicate)
		if err != nil {
			return nil, err
		}
		result = append(result, PersonRef{id: linked.ID()})
	}

	return result, nil
}

// resolveLinkedResource проверяет term как внутреннюю ссылку HDM, разрешает
// её через Resolver и проверяет, что linked Resource имеет ожидаемый класс
// (DEV-005 §6.4.1). Возвращает linked Resource.
//
// Ошибки:
//   - term не semantic.URI или некорректная внутренняя ссылка → CodeInvalid;
//   - ошибка Resolver сохраняется как есть (CodeNotFound для отсутствующего ресурса);
//   - Resolver вернул (nil, nil) → CodeInvalid;
//   - linked Resource без ожидаемого класса → CodeInvalid.
func resolveLinkedResource(term semantic.Term, resolver Resolver,
	expectedClass semantic.URI, predicate semantic.URI,
) (*semantic.Resource, error) {
	ref, ok := term.(semantic.URI)
	if !ok {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectPerson: значение %s должно быть semantic.URI, получен %T", predicate, term)
	}
	if !semantic.IsInternalRef(ref) {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectPerson: значение %s %s не является корректной внутренней ссылкой HDM", predicate, ref)
	}

	refID, err := internalRefID(ref)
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
			"domain: ProjectPerson: Resolver вернул nil Resource без ошибки для ссылки %s", ref)
	}
	if !linked.HasClass(expectedClass) {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectPerson: linked ресурс %s не имеет класс %s", ref, expectedClass)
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
func internalRefID(ref semantic.URI) (identity.ID, error) {
	id, err := identity.Parse(strings.TrimPrefix(string(ref), uriInternalRefPrefix))
	if err != nil {
		return identity.ID{}, domainerrors.Wrap(err, domainerrors.CodeInvalid,
			"domain: ProjectPerson: некорректная внутренняя ссылка "+string(ref))
	}
	return id, nil
}
