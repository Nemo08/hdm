package domain

import (
	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

// CRM URI, используемые проекцией Event (DEV-005 §4.2, §5.2).
// Канонический формат URI — официальные URI CIDOC CRM 7.1.3 (ADR-0001).
const (
	uriClassEvent                 = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")
	uriClassType                  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type")
	uriClassTimeSpan              = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E52_Time-Span")
	uriClassActor                 = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E39_Actor")
	uriPropHasType                = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P2_has_type")
	uriPropHasTimeSpan            = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P4_has_time-span")
	uriPropHadParticipant         = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P11_had_participant")
	uriPropBeginningIsQualifiedBy = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P79_beginning_is_qualified_by")
	uriPropEndIsQualifiedBy       = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P80_end_is_qualified_by")
)

// ProjectEvent извлекает Event (E5) из semantic.Resource (DEV-005 §4.2).
//
// Поведение:
//   - ID проекции совпадает с ID исходного Resource;
//   - P2 "has type" извлекает URI ссылки на linked E55 Type
//     в исходном порядке значений (см. extractTypes);
//   - P4 "has time-span" извлекает одиночную ссылку на linked E52 Time-Span
//     с текстовыми квалификациями границ P79/P80 (см. extractTimeSpan);
//   - P11 "had participant" извлекает все ссылки на linked E39 Actor
//     в исходном порядке значений (см. extractActorRefs);
//   - исходные Resources не изменяются;
//   - рекурсивная проекция связанных ресурсов не выполняется.
//
// Проверка профиля (DEV-006 §7.1, интеграция B1): перед созданием проекции
// проверяется уровень поддержки класса E5_Event в переданном Profile.
// Если уровень ниже SupportReadOnly (класс отсутствует в профиле или записан
// как SupportOpaque), проекция не создаётся и возвращается ошибка
// CodeUnsupported (§7.3). Проверка выполняется после проверки входных данных
// (HasClass): профиль описывает возможности прикладного слоя, а не
// валидность Resource; Profile не модифицируется.
func ProjectEvent(r *semantic.Resource, p profile.Profile, resolver Resolver) (*Event, error) {
	if r == nil {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectEvent: Resource не может быть nil")
	}
	if resolver == nil {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectEvent: Resolver не может быть nil")
	}
	if r.ID().IsZero() {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectEvent: Resource не имеет валидного ID")
	}
	if !r.HasClass(uriClassEvent) {
		return nil, domainerrors.New(domainerrors.CodeInvalid,
			"domain: ProjectEvent: Resource не имеет класс E5_Event")
	}
	if !p.IsSupported(uriClassEvent) {
		return nil, domainerrors.Newf(domainerrors.CodeUnsupported,
			"domain: ProjectEvent: конструкция %s не поддерживается прикладным слоем", uriClassEvent)
	}

	types, err := extractTypes(r, resolver)
	if err != nil {
		return nil, err
	}

	timeSpan, err := extractTimeSpan(r, resolver)
	if err != nil {
		return nil, err
	}

	participants, err := extractActorRefs(r, resolver)
	if err != nil {
		return nil, err
	}

	return &Event{
		id:           r.ID(),
		types:        types,
		timeSpan:     timeSpan,
		participants: participants,
	}, nil
}

// extractTypes извлекает P2 "has type" как []semantic.URI (DEV-005 §4.3).
// Требует Resolver для разрешения linked E55 Type Resources.
//
// Каждое значение P2 должно быть внутренней ссылкой HDM на ресурс E55 Type.
// В результат сохраняются URI ссылок на ресурсы E55 Type (не URI классов)
// в исходном порядке значений свойства.
// При отсутствии свойства возвращается инициализированный пустой срез, не nil.
func extractTypes(r *semantic.Resource, resolver Resolver) ([]semantic.URI, error) {
	terms := r.Props(uriPropHasType)
	if len(terms) == 0 {
		return []semantic.URI{}, nil
	}

	result := make([]semantic.URI, 0, len(terms))
	for _, term := range terms {
		linked, err := resolveLinkedResource("ProjectEvent", term, resolver, uriClassType, uriPropHasType)
		if err != nil {
			return nil, err
		}
		// Формат ссылки уже проверен (IsInternalRef и canonical UUID),
		// поэтому ссылка восстанавливается из ID linked Resource эквивалентно исходной.
		result = append(result, semantic.NewURIRef(linked.ID()))
	}

	return result, nil
}

// extractTimeSpan извлекает P4 "has time-span" как *TimeSpan (DEV-005 §4.3).
// Требует Resolver для разрешения linked E52 Time-Span Resource.
//
// Поле модели проекции одиночное: при отсутствии свойства возвращается nil,
// при нескольких значениях — CodeInvalid (неявный выбор одного значения
// и отбрасывание дополнительных не допускаются).
// Текстовые квалификации границ извлекаются из P79/P80 linked Resource;
// при отсутствии соответствующего свойства строка остаётся пустой.
func extractTimeSpan(r *semantic.Resource, resolver Resolver) (*TimeSpan, error) {
	terms := r.Props(uriPropHasTimeSpan)
	if len(terms) == 0 {
		// Отсутствие P4 не является ошибкой: поле проекции Time-Span
		// одиночное и остаётся nil (DEV-005 §4.3).
		return nil, nil //nolint:nilnil // отсутствие свойства — штатная семантика поля проекции
	}
	if len(terms) > 1 {
		return nil, domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: ProjectEvent: свойство %s имеет несколько значений, "+
				"поле проекции одиночного TimeSpan не допускает неявного выбора", uriPropHasTimeSpan)
	}

	linked, err := resolveLinkedResource("ProjectEvent", terms[0], resolver, uriClassTimeSpan, uriPropHasTimeSpan)
	if err != nil {
		return nil, err
	}

	ts := TimeSpan{id: linked.ID()}

	begin, err := firstLiteralValue("ProjectEvent", linked, uriPropBeginningIsQualifiedBy)
	if err != nil {
		return nil, err
	}
	ts.beginQualification = begin

	end, err := firstLiteralValue("ProjectEvent", linked, uriPropEndIsQualifiedBy)
	if err != nil {
		return nil, err
	}
	ts.endQualification = end

	return &ts, nil
}

// firstLiteralValue возвращает значение первого Literal свойства predicate
// ресурса r. Используется для P79/P80, где при нескольких значениях
// сохраняется первое (DEV-005 §3.2).
//
// При отсутствии свойства возвращается пустая строка.
// Если первое значение не semantic.Literal — CodeInvalid.
func firstLiteralValue(projector string, r *semantic.Resource, predicate semantic.URI) (string, error) {
	terms := r.Props(predicate)
	if len(terms) == 0 {
		return "", nil
	}

	lit, ok := terms[0].(semantic.Literal)
	if !ok {
		return "", domainerrors.Newf(domainerrors.CodeInvalid,
			"domain: %s: первое значение %s должно быть semantic.Literal, получен %T", projector, predicate, terms[0])
	}
	return lit.Value(), nil
}

// extractActorRefs извлекает все участники события (P11 "had participant")
// как []ActorRef в исходном порядке значений свойства (DEV-005 §4.3).
// Требует Resolver для разрешения linked E39 Actor Resources.
//
// Проверяется наличие класса E39_Actor; проверка иерархии подклассов
// (E21 Person, E74 Group) не выполняется (DEV-005 §6.4.1).
// При отсутствии свойства возвращается инициализированный пустой срез, не nil.
func extractActorRefs(r *semantic.Resource, resolver Resolver) ([]ActorRef, error) {
	return extractRefs("ProjectEvent", r, uriPropHadParticipant, uriClassActor, resolver,
		func(id identity.ID) ActorRef { return ActorRef{id: id} })
}
