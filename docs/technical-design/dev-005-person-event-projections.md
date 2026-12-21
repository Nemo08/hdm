# DEV-005. Проектирование минимальных проекций Person и Event

Проект: Historical Data Model (HDM)  
Этап: Stage 0 — Technical Prototype  
Тип задачи: Architecture / Technical Design  
Статус: Proposed (ожидает архитектурного ревью)  
Дата: 2026-12-21

---

## 1. Цель

Подготовить конкретный контракт типизированных проекций `Person` (CIDOC CRM E21) и `Event` (E5) поверх существующего `semantic.Resource`.

Это подготовка к эксперименту 2 из DEV-003 §9.2. Документ определяет структуры, API проекторов и поведение при различных сценариях.

---

## 2. Контекст

### 2.1. Гипотеза из DEV-003 §9.2

**Гипотеза**: типизированные проекции (Person из E21, Event из E5) упрощают разработку для часто используемых CRM-конструкций.

**Минимальный scope**:
- Пакет `internal/domain` с типами `Person`, `Event`.
- Проекторы `ProjectPerson`, `ProjectEvent` из `semantic.Resource`.
- Unit-тесты: успешная проекция, ошибка при неверном классе.

**Критерий успеха**: проекторы извлекают данные из графа; валидация CRM-классов работает.

**Что НЕ должно проверяться**: производительность проекций vs прямая работа с графом (отдельный эксперимент §9.6).

### 2.2. Архитектурный подход (DEV-003 §2.3)

**Гибридная модель**:
- **Semantic Layer**: `Resource + map[URI][]Term` — упрощённый RDF Graph.
- **Application Layer**: типизированные проекции для прикладной логики.
- **Projectors**: преобразуют `semantic.Resource` → типизированные структуры.

**Ключевое правило**: проекции не заменяют семантический слой, а предоставляют типобезопасный доступ к данным для прикладного кода.

### 2.3. CIDOC CRM 7.1.3 классы

**E21 Person**:
- Subclass: E20 Biological Object, E39 Actor.
- Multiple instantiation: E21 Person + E74 Group.
- Минимальные свойства для генеалогического сценария.

**E5 Event**:
- Subclass: E4 Period.
- Минимальные свойства для временной аннотации.

---

## 3. Минимальные поля проекций

### 3.1. Person (E21)

**Назначение**: представление человека для генеалогических и идентификационных сценариев.

**Минимальный набор полей**:

```go
type Person struct {
    id          identity.ID
    name        []Appellation  // P1 isIdentifiedBy → E41 Appellation
    birthEvent  *Event         // P98 broughtIntoLife → E67 Birth
    deathEvent  *Event         // P100 wasDeathOf → E69 Death
    parents     []PersonRef    // P152 hasParent → E21 Person
}

type Appellation struct {
    value      string      // значение appellations
    datatype   semantic.URI // xsd:string, и т.п.
    language   string      // языковой тег (если есть)
}

type PersonRef struct {
    id identity.ID  // ссылка на Parent Resource
}
```

**Обоснование выбора**:

1. **name (P1 isIdentifiedBy)**: основная идентификация человека. E41 Appellation может содержать несколько имён (полное, краткое, прозвище).

2. **birthEvent (P98 broughtIntoLife)**: связь с событием рождения (E67 Birth). Позволяет получить временной диапазон и место рождения.

3. **deathEvent (P100 wasDeathOf)**: связь с событием смерти (E69 Death). Аналогично birth.

4. **parents (P152 hasParent)**: ссылки на родителей. В CRM P152 может указывать на нескольких Person (мать, отец, усыновители).

**Что НЕ включается в минимальную проекцию**:
- E22 HumanMadeThing (артефакты, связанные с человеком).
- P87 isIdentifiedBy (идентификационные коды).
- P107 hasCurrentOrFormerResidence (местопребывание).
- Прочие свойства E21 — расширяются в последующих итерациях.

### 3.2. Event (E5)

**Назначение**: представление исторического события для временных сценариев.

**Минимальный набор полей**:

```go
type Event struct {
    id          identity.ID
    type        []semantic.URI  // P16i wasClassifiedBy → E55 Type
    timeSpan    *TimeSpan       // P4 hasTimeSpan → E52 Time-Span
    participants []PersonRef    // P11 hadParticipant → E21 Person (опционально)
}

type TimeSpan struct {
    id          identity.ID
    begin       string          // P7 beginningOf (или P82 atSomeTimeWithin)
    end         string          // P81 endOf (или P82 atSomeTimeWithin)
    uncertainty string          // P90 hasValue (для неопределённых дат)
}
```

**Обоснование выбора**:

1. **type (P16i wasClassifiedBy)**: типизация события (E55 Type). В CRM одно событие может иметь несколько типов.

2. **timeSpan (P4 hasTimeSpan)**: временной диапазон события. E52 Time-Span содержит begin/end.

3. **participants (P11 hadParticipant)**: участники события. Опционально, но полезно для генеалогии (кто родился, кто умер).

**Что НЕ включается в минимальную проекцию**:
- P3 hasNote (примечания).
- P7 beginningOf / P81 endOf (используются внутри TimeSpan).
- P163 wasInfluencedBy (влияния).
- Прочие свойства E5 — расширяются в последующих итерациях.

---

## 4. API проекторов

### 4.1. ProjectPerson

```go
// ProjectPerson извлекает Person из semantic.Resource.
// Возвращает ошибку, если Resource не имеет класса E21 Person.
// 
// Поведение:
// - P1 isIdentifiedBy: извлекает все Appellation (E41) как []Appellation.
// - P98 broughtIntoLife: извлекает birth Event (E67), рекурсивно проектирует.
// - P100 wasDeathOf: извлекает death Event (E69), рекурсивно проектирует.
// - P152 hasParent: извлекает все Parent Resource (E21) как []PersonRef.
//
// Ошибки:
// - Resource не имеет класса crm:E21Person → ошибка "неверный класс".
// - Не удалось спроецировать связанный Resource → ошибка с деталями.
func ProjectPerson(r *semantic.Resource) (*Person, error)
```

**Валидация**:
- Проверяет наличие класса `crm:E21Person` через `r.HasClass()`.
- Если класса нет — возвращает ошибку с кодом `CodeInvalid`.

### 4.2. ProjectEvent

```go
// ProjectEvent извлекает Event из semantic.Resource.
// Возвращает ошибку, если Resource не имеет класса E5 Event.
//
// Поведение:
// - P16i wasClassifiedBy: извлекает все E55 Type как []semantic.URI.
// - P4 hasTimeSpan: извлекает TimeSpan (E52), рекурсивно проектирует.
// - P11 hadParticipant: извлекает все участники (E21) как []PersonRef.
//
// Ошибки:
// - Resource не имеет класса crm:E5Event → ошибка "неверный класс".
// - Не удалось спроецировать связанный Resource → ошибка с деталями.
func ProjectEvent(r *semantic.Resource) (*Event, error)
```

**Валидация**:
- Проверяет наличие класса `crm:E5Event` через `r.HasClass()`.
- Если класса нет — возвращает ошибку с кодом `CodeInvalid`.

### 4.3. Вспомогательные функции

```go
// extractAppellations извлекает P1 isIdentifiedBy как []Appellation.
func extractAppellations(r *semantic.Resource) ([]Appellation, error)

// extractTimeSpan извлекает P4 hasTimeSpan как *TimeSpan.
func extractTimeSpan(r *semantic.Resource) (*TimeSpan, error)

// extractEventRefs извлекает ссылки на Event (birth/death) как *EventRef.
func extractEventRefs(r *semantic.Resource, predicate semantic.URI) (*EventRef, error)

// extractPersonRefs извлекает ссылки на Person как []PersonRef.
func extractPersonRefs(r *semantic.Resource, predicate semantic.URI) ([]PersonRef, error)
```

---

## 5. Соответствие CRM-свойств полям проекций

### 5.1. Person (E21)

| CRM Property | CRM Class | Поле Person | Тип данных | Опционально |
|--------------|-----------|-------------|------------|-------------|
| P1 isIdentifiedBy | E41 Appellation | name | []Appellation | Да |
| P98 broughtIntoLife | E67 Birth | birthEvent | *Event | Да |
| P100 wasDeathOf | E69 Death | deathEvent | *Event | Да |
| P152 hasParent | E21 Person | parents | []PersonRef | Да |

**Примечание**: в минимальной проекции все поля опциональны, так как не все Person имеют полные данные.

### 5.2. Event (E5)

| CRM Property | CRM Class | Поле Event | Тип данных | Опционально |
|--------------|-----------|------------|-------------|-------------|
| P16i wasClassifiedBy | E55 Type | type | []semantic.URI | Да |
| P4 hasTimeSpan | E52 Time-Span | timeSpan | *TimeSpan | Да |
| P11 hadParticipant | E21 Person | participants | []PersonRef | Да |

**Примечание**: timeSpan может отсутствовать для событий без временной аннотации.

---

## 6. Поведение при различных сценариях

### 6.1. Отсутствие обязательных свойств

**Сценарий**: Person не имеет свойства P1 isIdentifiedBy.

**Поведение**: поле `name` остаётся пустым срезом (`[]Appellation{}`). Это не ошибка — свойство опционально в минимальной проекции.

**Обоснование**: в исторических данных не всегда известны все имена человека. Пустое значение отражает неопределённость, а не ошибку.

### 6.2. Неверные типы значений

**Сценарий**: свойство P1 hasLiteral со значением типа `xsd:integer` вместо `xsd:string`.

**Поведение**: проектор возвращает ошибку с кодом `CodeInvalid` и сообщением о несовместимом типе.

**Пример**:
```go
// Resource имеет P1 → Literal("123", "xsd:integer", "")
// Ожидалось: Literal с datatype xsd:string
// Результат: ошибка "неверный тип для Appellation"
```

### 6.3. Несколько значений одного свойства

**Сценарий**: Person имеет несколько P1 isIdentifiedBy (разные имена).

**Поведение**: все значения извлекаются в `[]Appellation`. Порядок сохраняется как в исходном Resource.

**Пример**:
```go
// Resource имеет:
// P1 → Literal("Иван", "xsd:string", "")
// P1 → Literal("Ivan", "xsd:string", "")
// P1 → Literal("Иван Петров", "xsd:string", "")
// Результат: name = [Appellation{"Иван"}, Appellation{"Ivan"}, Appellation{"Иван Петров"}]
```

### 6.4. Несколько CRM-классов у ресурса

**Сценарий**: Resource имеет классы `crm:E21Person` и `crm:E74Group`.

**Поведение**: ProjectPerson успешна, если есть хотя бы один из требуемых классов. Multiple instantiation поддерживается.

**Проверка**:
```go
if !r.HasClass(semantic.URI("crm:E21Person")) {
    return nil, domainerrors.New(domainerrors.CodeInvalid, "Resource не является Person")
}
```

**Примечание**: в минимальной проекции проверяется только основной класс. Расширенная валидация (проверка подклассов) — в последующих итерациях.

### 6.5. Наличие неизвестных свойств

**Сценарий**: Resource имеет свойство `crm:PXXX` (неизвестное свойство).

**Поведение**: неизвестные свойства игнорируются проектором. Они остаются в Resource, но не извлекаются в типизированную структуру.

**Обоснование**: проекция извлекает только известные поля. неизвестные свойства не теряются в Resource, но и не блокируют проекцию.

### 6.6. Связанные ресурсы не найдены

**Сценарий**: Person имеет P152 hasParent → URI, но соответствующий Resource отсутствует в графе.

**Поведение**: проектор возвращает ошибку с кодом `CodeNotFound` и сообщением об отсутствующем ресурсе.

**Альтернатива** (обсуждается): пропустить отсутствующие ссылки и логировать предупреждение. Требует решения архитектора.

---

## 7. Связь проекции с исходным Resource

### 7.1. Сохранение идентичности

**Принцип**: проекция не копирует данные, а ссылается на исходный Resource через `identity.ID`.

```go
type Person struct {
    id identity.ID  // тот же ID, что и у Resource
    // ...
}
```

**Следствие**: 
- Изменение Resource должно отражаться в проекции.
- Но проекция не содержит ссылок на Resource — она извлечена один раз.

### 7.2. Изменения в Resource

**Проблема**: если Resource изменяется после проекции, проекция устаревает.

**Варианты решения**:

1. **Перепроецировать при каждом доступе**: гарантиру актуальность, но дорого.
2. **Кэшировать проекции с инвалидацией**: сложно, требует event sourcing.
3. **Иммутабельные проекции**: проекция создаётся один раз, Resource не изменяется после.

**Рекомендация для DEV-005**: использовать вариант 3 (иммутабельные проекции) для прототипа. Resource создаётся через `semantic.New()`, заполняется, затем проектируется. Изменения после проекции — запрещены.

**Обоснование**: упрощает прототип, позволяет проверить гипотезу без сложной синхронизации.

### 7.3. Zero-value Resource

**Проблема**: Go zero-value `Resource` безопасен для использования (AddProp инициализирует map), но не имеет валидного UUIDv7.

**Разграничение**:

1. **Go zero-value безопасность**:
   - `var r semantic.Resource` — безопасно вызывать `AddProp`, `AddClass`.
   - Map инициализируется при первом использовании.
   - Это гарантия Go, не доменная.

2. **Доменная валидность**:
   - `r.ID().IsZero()` — ресурс не имеет UUIDv7.
   - Проектация zero-value Resource должна возвращать ошибку.
   - Проверка в ProjectPerson/ProjectEvent: `if r.ID().IsZero() { return error }`.

**Пример**:
```go
var r semantic.Resource
r.AddClass(semantic.URI("crm:E21Person"))
// r.ID().IsZero() == true
// ProjectPerson(&r) → ошибка "ресурс не имеет валидного ID"
```

**Вывод**: Go zero-value безопасность ≠ доменная валидность. Проекторы должны проверять наличие валидного ID.

---

## 8. Примеры успешного и ошибочного преобразования

### 8.1. Успешная проекция Person

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("crm:E21Person"))

// P1 isIdentifiedBy
nameLit, _ := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
r.AddProp(semantic.URI("crm:P1_isIdentifiedBy"), nameLit)

// P98 broughtIntoLife → birth event
birthID, _ := identity.New()
birthRef := semantic.NewURIRef(birthID)
r.AddProp(semantic.URI("crm:P98_broughtIntoLife"), birthRef)

// Результат:
// Person {
//   id: r.ID(),
//   name: [Appellation{"Иван", "xsd:string", ""}],
//   birthEvent: ProjectEvent(birthResource),
// }
```

### 8.2. Ошибка: неверный класс

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("crm:E5Event")) // не E21 Person

// Результат:
// ProjectPerson(r) → ошибка "Resource не является Person"
```

### 8.3. Ошибка: некорректный тип Literal

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("crm:E21Person"))

// P1 → Literal с неверным datatype
wrongLit, _ := semantic.NewLiteral("123", semantic.URI("xsd:integer"), "")
r.AddProp(semantic.URI("crm:P1_isIdentifiedBy"), wrongLit)

// Результат:
// ProjectPerson(r) → ошибка "неверный тип для Appellation"
```

### 8.4. Успешная проекция Event

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("crm:E5Event"))

// P16i wasClassifiedBy
typeURI := semantic.URI("crm:E55Type")
r.AddProp(semantic.URI("crm:P16i_wasClassifiedBy"), typeURI)

// P4 hasTimeSpan → time span
timespanID, _ := identity.New()
timespanRef := semantic.NewURIRef(timespanID)
r.AddProp(semantic.URI("crm:P4_hasTimeSpan"), timespanRef)

// Результат:
// Event {
//   id: r.ID(),
//   type: [semantic.URI("crm:E55Type")],
//   timeSpan: ProjectTimeSpan(timespanResource),
// }
```

---

## 9. Открытые вопросы и компромиссы

### 9.1. Синхронизация между слоями

**Вопрос**: как обеспечивать актуальность проекций при изменении Resource?

**Варианты**:
1. Иммутабельные проекции (DEV-005 рекомендация).
2. Event sourcing + инвалидация кэша.
3. Перепроецирование при каждом доступе.

**Компромисс**: для прототипа выбран вариант 1 (иммутабельность). Это упрощает реализацию, но не масштабируется на приложения с изменяемыми данными.

### 9.2. Валидация CRM-ограничений

**Вопрос**: должна ли проекция проверять допустимость свойств для класса?

**Пример**: может ли E21 Person иметь свойство P4 hasTimeSpan (обычно для Event)?

**Варианты**:
1. Игнорировать неизвестные свойства (DEV-005 рекомендация для минимальной проекции).
2. Валидировать через SHACL.
3. Ручные валидаторы для каждого класса.

**Компромисс**: минимальная проекция игнорирует неизвестные свойства. Полная валидация — в последующих итерациях (§9.7 DEV-003).

### 9.3. Рекурсивная проекция

**Вопрос**: должна ли ProjectPerson рекурсивно проектировать связанные Event?

**Пример**: P98 broughtIntoLife → E67 Birth → нужно ли вызывать ProjectEvent для birth resource?

**Варианты**:
1. Да, рекурсивно (DEV-005 рекомендация).
2. Нет, только ссылки на ID.

**Компромисс**: рекурсивная проекция удобнее для прикладного кода, но может привести к циклам. Требуется защита от циклических ссылок.

### 9.4. Отсутствующие ссылки

**Вопрос**: что делать, если P152 hasParent указывает на несуществующий Resource?

**Варианты**:
1. Ошибка (DEV-005 рекомендация).
2. Пропустить ссылку и логировать предупреждение.

**Компромисс**: ошибка гарантирует целостность, но может блокировать проекцию из-за неполных данных. Требует решения архитектора.

### 9.5. Zero-value Resource

**Вопрос**: должна ли проекция проверять `r.ID().IsZero()`?

**Ответ**: да, это доменная валидность. Go zero-value безопасность не гарантирует валидный UUIDv7.

---

## 10. Критерии успешности будущего прототипа

### 10.1. Функциональные критерии

1. **ProjectPerson** успешно извлекает Person из Resource с классом E21.
2. **ProjectEvent** успешно извлекает Event из Resource с классом E5.
3. Ошибки возвращаются при отсутствии класса.
4. Несколько значений свойства извлекаются корректно.
5. Связанные ресурсы проектируются рекурсивно.

### 10.2. Нефункциональные критерии

1. **Типобезопасность**: все поля типизированы, нет `interface{}`.
2. **Тестируемость**: все сценарии покрыты unit-тестами.
3. **Иммутабельность**: проекции не изменяются после создания.
4. **Без новых зависимостей**: используются только стандартные пакеты и `internal/domain`.

### 10.3. Что НЕ проверяется

1. Производительность проекций vs прямая работа с графом (§9.6 DEV-003).
2. Синхронизация при изменяемых данных.
3. Полная CRM-валидация (SHACL).
4. Extensions (CRMgeo, CRMsci).

---

## 11. План реализации

### 11.1. Итерация 1: Базовые проекции

**Scope**:
- Реализовать `Person` и `Event` структуры.
- Реализовать `ProjectPerson` и `ProjectEvent`.
- Unit-тесты: успешная проекция, ошибка при неверном классе.

**Критерий завершения**: тесты проходят, проекции извлекают данные.

### 11.2. Итерация 2: Вспомогательные функции

**Scope**:
- Реализовать `extractAppellations`, `extractTimeSpan`, `extractEventRefs`, `extractPersonRefs`.
- Обработка нескольких значений свойств.
- Рекурсивная проекция связанных ресурсов.

**Критерий завершения**: все свойства извлекаются корректно.

### 11.3. Итерация 3: Валидация и ошибки

**Scope**:
- Проверка типа Literal (datatype, language).
- Обработка отсутствующих ссылок.
- Проверка zero-value Resource.

**Критерий завершения**: все ошибочные сценарии покрыты тестами.

---

## 12. Связь с другими документами

- **DEV-003**: эксперимент 2 (§9.2), гибридная модель (§2.3), ограничения модели (§2.2).
- **DEV-004**: реализация `semantic.Resource`, проверка гипотезы §9.1.
- **CIDOC CRM 7.1.3**: спецификация классов E21 Person, E5 Event, E52 Time-Span.
- **AGENTS.md**: §4 (архитектура), §14 (запрет антипаттернов).

---

## 13. Заключение

DEV-005 определяет минимальный контракт типизированных проекций Person и Event поверх `semantic.Resource`. Проекции извлекают данные из семантического графа и предоставляют типобезопасный доступ для прикладного кода.

**Ключевые решения**:
1. Иммутабельные проекции (без синхронизации).
2. Игнорирование неизвестных свойств.
3. Рекурсивная проекция связанных ресурсов.
4. Проверка доменной валидности (UUIDv7) в проекторах.

**Следующий шаг**: реализация прототипа проекций (итерация 1) и проверка гипотезы DEV-003 §9.2.