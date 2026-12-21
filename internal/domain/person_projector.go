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
	uriPropIsIdentifiedBy  = semantic.URI("crm:P1_isIdentifiedBy")
	uriPropSymbolicContent = semantic.URI("crm:P190_hasSymbolicContent")

	uriInternalRefPrefix = "urn:hdm:resource:"
)

// ProjectPerson извлекает Person (E21) из semantic.Resource (DEV-005 §4.1).
//
// Поведение:
//   - ID проекции совпадает с ID исходного Resource;
//   - P1 "is identified by" извлекает linked E41 Appellation через Resolver
//     в исходном порядке значений (см. extractAppellations);
//   - связи P98i, P100i и P152 пока не извлекаются (отдельная итерация);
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

	return &Person{
		id:    r.ID(),
		names: names,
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
		ref, ok := term.(semantic.URI)
		if !ok {
			return nil, domainerrors.Newf(domainerrors.CodeInvalid,
				"domain: ProjectPerson: значение P1 должно быть semantic.URI, получен %T", term)
		}
		if !semantic.IsInternalRef(ref) {
			return nil, domainerrors.Newf(domainerrors.CodeInvalid,
				"domain: ProjectPerson: значение P1 %s не является корректной внутренней ссылкой HDM", ref)
		}

		refID, err := internalRefID(ref)
		if err != nil {
			return nil, err
		}

		appRes, err := resolver.Resolve(refID)
		if err != nil {
			// Ошибка Resolver сохраняется как есть (CodeNotFound для отсутствующего ресурса).
			return nil, err
		}
		if appRes == nil {
			// Защита от некорректной реализации Resolver: (nil, nil) недопустим.
			return nil, domainerrors.Newf(domainerrors.CodeInvalid,
				"domain: ProjectPerson: Resolver вернул nil Resource без ошибки для ссылки %s", ref)
		}
		if !appRes.HasClass(uriClassAppellation) {
			return nil, domainerrors.Newf(domainerrors.CodeInvalid,
				"domain: ProjectPerson: linked ресурс %s не имеет класс crm:E41Appellation", ref)
		}

		app, err := projectAppellation(appRes)
		if err != nil {
			return nil, err
		}
		result = append(result, app)
	}

	return result, nil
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
