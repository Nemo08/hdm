# DEV-005. Проектирование минимальных проекций Person и Event

Проект: Historical Data Model (HDM)  
Этап: Stage 0 — Technical Prototype  
Тип задачи: Architecture / Technical Design  
Статус: Accepted (архитектурное ревью проведено; формат CRM URI зафиксирован в ADR-0001)  
Дата: 2026-12-21  
Обновлено: 2026-12-22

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

**О префиксе `crm:`** (ADR-0001): в документации `crm:` — сокращение, привязанное к официальному базовому URI `http://www.cidoc-crm.org/cidoc-crm/`; фрагмент после него — официальный идентификатор CIDOC CRM 7.1.3 (например, `crm:E21_Person`, `crm:P1_is_identified_by`). Каноническое значение, хранимое в коде (`semantic.URI`), — полный URI (например, `http://www.cidoc-crm.org/cidoc-crm/E21_Person`); сокращённая форма `crm:` используется в прозе, таблицах и концептуальных RDF-примерах для читаемости; в Go-примерах показывается полный URI, поскольку механизм развёртывания префиксов в коде отсутствует.

---

## 3. Минимальные поля проекций

### 3.1. Person (E21)

**Назначение**: представление человека для генеалогических и идентификационных сценариев.

**Минимальный набор полей**:

```go
type Person struct {
    id          identity.ID
    names       []Appellation  // P1 isIdentifiedBy → E41 Appellation
    birthEvent  *EventRef      // P98i "was born" → E67 Birth (URI: crm:P98i_was_born)
    deathEvent  *EventRef      // P100i "died in" → E69 Death (URI: crm:P100i_died_in)
    parents     []PersonRef    // P152 has parent → E21 Person
}

type Appellation struct {
    id         identity.ID  // ссылка на Resource класса E41 Appellation
    value      string       // значение appellations (из P190 "has symbolic content")
    datatype   semantic.URI // xsd:string, и т.п.
    language   string       // языковой тег (если есть)
}

type PersonRef struct {
    id identity.ID  // ссылка на Parent Resource
}

type EventRef struct {
    id identity.ID  // ссылка на Event Resource (E5 или подкласс)
}
```

**Обоснование выбора**:

1. **names (P1 isIdentifiedBy)**: основная идентификация человека. P1 связывает Person с E41 Appellation (отдельный CRM-ресурс, не прямое строковое значение). E41 Appellation может содержать несколько имён (полное, краткое, прозвище). В первом прототипе значение Appellation извлекается через P190 "has symbolic content" (linked E41 Appellation → string literal). Если у linked E41 Appellation несколько значений P190, сохраняется первое значение как `value`.

   **Примечание**: P190 "has symbolic content" подтверждена в CIDOC CRM 7.1.3 как свойство для извлечения строкового содержимого E41 Appellation.

2. **birthEvent (P98i "was born")**: связь с событием рождения (E67 Birth). P98i — обратное свойство P98, URI `crm:P98i_was_born`, направление: E21 Person → E67 Birth. Позволяет получить временной диапазон и место рождения.

3. **deathEvent (P100i "died in")**: связь с событием смерти (E69 Death). P100i — обратное свойство P100, URI `crm:P100i_died_in`, направление: E21 Person → E69 Death. Аналогично birth.

4. **parents (P152 has parent)**: ссылки на родителей. P152 связывает E21 Person с E21 Person (родительская связь). В CRM P152 может указывать на нескольких Person (мать, отец, усыновители).

**Что НЕ включается в минимальную проекцию**:
- E22 HumanMadeThing (артефакты, связанные с человеком).
- P48 has preferred identifier (предпочтительный идентификатор, E42 Identifier).
- P74 has current or former residence (местопребывание, E53 Place).
- Прочие свойства E21 — расширяются в последующих итерациях.

### 3.2. Event (E5)

**Назначение**: представление исторического события для временных сценариев.

**Минимальный набор полей**:

```go
type Event struct {
    id           identity.ID
    types        []semantic.URI  // P2 has type → E55 Type (ссылки на instances)
    timeSpan     *TimeSpan       // P4 has time-span → E52 Time-Span
    participants []ActorRef      // P11 had participant → E39 Actor (опционально)
}

type TimeSpan struct {
    id                 identity.ID
    beginQualification string   // P79 beginning is qualified by (E62 String)
    endQualification   string   // P80 end is qualified by (E62 String)
}

// ActorRef — ссылка на E39 Actor (родительский класс для Person и Group).
// Используется в participants события.
type ActorRef struct {
    id identity.ID
}
```

**Обоснование выбора**:

1. **types (P2 has type)**: типизация события через E55 Type. P2 связывает любую CRM-сущность с E55 Type. В CRM одно событие может иметь несколько типов. Поле содержит URI ссылок на конкретные ресурсы-экземпляры E55 Type (не URI классов).

2. **timeSpan (P4 has time-span)**: временной диапазон события. P4 связывает E2 Temporal Entity с E52 Time-Span. E52 Time-Span содержит текстовые квалификации начала и конца через P79 "beginning is qualified by" и P80 "end is qualified by" (специализации P3 has note для E62 String). P79/P80 — это текстовые описания границ, а не сами временные интервалы. Полноценная модель временных примитивов (E61 Time Primitive, связь E52 Time-Span с E61 через P81/P82, временные интервалы как xsd dateTime) остаётся за рамками DEV-005.

   **Ограничение прототипа**: если у E52 Time-Span несколько значений P79 или P80, сохраняется первое значение как строковая квалификация.

3. **participants (P11 had participant)**: участники события. P11 связывает E5 Event с E39 Actor (более широкий класс, чем E21 Person). Опционально, но полезно для генеалогии (кто родился, кто умер). Тип поля — []ActorRef, не []PersonRef, так как participant может быть группой (E74 Group).

**Что НЕ включается в минимальную проекцию**:
- P3 has note (примечания).
- P7 "took place at" (E4 Period → E53 Place), P8 "took place on or within" (E4 Period → E18 Physical Thing) — местоположение события.
- P163 was influenced by (влияния).
- Полноценная модель временных примитивов: E61 Time Primitive, связь E52 Time-Span с E61 через P81/P82, временные интервалы как xsd dateTime. Проектируется в последующих итерациях после уточнения требований DEV-003.
- Прочие свойства E5 — расширяются в последующих итерациях.

---

## 4. API проекторов

> **Статус (DEV-006, итерация B)**: сигнатуры `ProjectPerson`/`ProjectEvent` изменены интеграцией B1 (DEV-006 §7.2, ревью 001): добавлен параметр `profile.Profile`, проверка уровня поддержки класса по правилам DEV-006 §7.1 и код ошибки `CodeUnsupported` (§7.3). Описания ниже сохранены как исходные и не переписываются задним числом.

### 4.1. ProjectPerson

```go
// ProjectPerson извлекает Person из semantic.Resource.
// Возвращает ошибку, если Resource не имеет класса E21 Person.
// 
// Поведение:
// - P1 isIdentifiedBy: извлекает все Appellation (E41) как []Appellation.
//   Значение Appellation извлекается через P190 "has symbolic content" (первое значение).
// - P98i "was born": извлекает birth Event (E67) как ссылку *EventRef.
// - P100i "died in": извлекает death Event (E69) как ссылку *EventRef.
// - P152 hasParent: извлекает все Parent Resource (E21) как []PersonRef.
//
// Resolver используется для разрешения linked Resources по identity.ID.
// Проекции не рекурсивно вкладываются — только ссылки на ID связанных ресурсов.
//
// Ошибки:
// - Resource не имеет класса crm:E21_Person → ошибка "неверный класс".
// - Linked Resource не найден → ошибка CodeNotFound.
// - Linked Resource имеет неверный класс → ошибка CodeInvalid.
// - Несколько значений одиночных свойств (P98i "was born", P100i "died in") → ошибка CodeInvalid.
func ProjectPerson(r *semantic.Resource, resolver Resolver) (*Person, error)
```

**Валидация**:
- Проверяет наличие класса `crm:E21_Person` через `r.HasClass()`.
- Если класса нет — возвращает ошибку с кодом `CodeInvalid`.

### 4.2. ProjectEvent

```go
// ProjectEvent извлекает Event из semantic.Resource.
// Возвращает ошибку, если Resource не имеет класса E5 Event.
//
// Поведение:
// - P2 has type: извлекает все E55 Type instances через Resolver, результат — []semantic.URI (resource URIs экземпляров, не классов).
// - P4 has time-span: извлекает TimeSpan (E52) как ссылку *TimeSpan.
// - P11 had participant: извлекает все участники (E39 Actor) как []ActorRef.
//
// Resolver используется для разрешения linked Resources по identity.ID.
// Проекции не рекурсивно вкладываются — только ссылки на ID связанных ресурсов.
//
// Ошибки:
// - Resource не имеет класса crm:E5_Event → ошибка "неверный класс".
// - Linked Resource не найден → ошибка CodeNotFound.
// - Linked Resource имеет неверный класс → ошибка CodeInvalid.
// - Несколько значений свойства P4 "has time-span" → ошибка CodeInvalid.
func ProjectEvent(r *semantic.Resource, resolver Resolver) (*Event, error)
```

**Валидация**:
- Проверяет наличие класса `crm:E5_Event` через `r.HasClass()`.
- Если класса нет — возвращает ошибку с кодом `CodeInvalid`.

### 4.3. Вспомогательные функции

```go
// extractAppellations извлекает P1 "is identified by" как []Appellation.
// Требует Resolver для разрешения linked E41 Resources.
// Значение имени извлекается через P190 разрешённого Resource (первое значение).
func extractAppellations(r *semantic.Resource, resolver Resolver) ([]Appellation, error)

// extractTimeSpan извлекает P4 "has time-span" как *TimeSpan.
// Требует Resolver для разрешения linked E52 Resource.
// Поле модели проекции одиночное: несколько значений P4 — CodeInvalid.
// Квалификации границ извлекаются из P79/P80 linked Resource (первое значение).
func extractTimeSpan(r *semantic.Resource, resolver Resolver) (*TimeSpan, error)

// extractEventRef извлекает ссылку на Event (birth/death) как *EventRef.
// Требует Resolver для разрешения linked Resource и проверки ожидаемого класса
// (E67 Birth или E69 Death). Поле модели проекции одиночное:
// несколько значений свойства — CodeInvalid.
func extractEventRef(r *semantic.Resource, predicate semantic.URI, expectedClass semantic.URI, resolver Resolver) (*EventRef, error)

// extractPersonRefs извлекает все ссылки на родителей (P152 "has parent")
// как []PersonRef в исходном порядке значений свойства.
// Требует Resolver для разрешения linked E21 Resources.
func extractPersonRefs(r *semantic.Resource, predicate semantic.URI, resolver Resolver) ([]PersonRef, error)

// extractActorRefs извлекает всех участников события (P11 "had participant")
// как []ActorRef в исходном порядке значений свойства.
// Требует Resolver для разрешения linked E39 Actor Resources.
func extractActorRefs(r *semantic.Resource, resolver Resolver) ([]ActorRef, error)

// extractTypes извлекает P2 "has type" как []semantic.URI — ссылки на linked
// E55 Type Resources (не URI классов) в исходном порядке значений свойства.
// Требует Resolver для разрешения linked E55 Type Resources.
func extractTypes(r *semantic.Resource, resolver Resolver) ([]semantic.URI, error)
```

---

## 5. Соответствие CRM-свойств полям проекций

### 5.1. Person (E21)

| CRM Property | CRM Class | Поле Person | Тип данных | Опционально |
|--------------|-----------|-------------|------------|-------------|
| P1 is identified by | E41 Appellation | names | []Appellation | Да |
| P98i "was born" | E67 Birth | birthEvent | *EventRef | Да |
| P100i "died in" | E69 Death | deathEvent | *EventRef | Да |
| P152 has parent | E21 Person | parents | []PersonRef | Да |

**Примечание**: в минимальной проекции все поля опциональны, так как не все Person имеют полные данные.

### 5.2. Event (E5)

| CRM Property | CRM Class | Поле Event | Тип данных | Опционально |
|--------------|-----------|------------|-------------|-------------|
| P2 has type | E55 Type | types | []semantic.URI | Да |
| P4 has time-span | E52 Time-Span | timeSpan | *TimeSpan | Да |
| P11 "had participant" | E39 Actor | participants | []ActorRef | Да |

**Примечание**: timeSpan может отсутствовать для событий без временной аннотации. P11 использует E39 Actor (более широкий класс, чем E21 Person).

---

## 6. Поведение при различных сценариях

### 6.1. Отсутствие обязательных свойств

**Сценарий**: Person не имеет свойства P1 isIdentifiedBy.

**Поведение**: поле `names` остаётся пустым срезом (`[]Appellation{}`). Это не ошибка — свойство опционально в минимальной проекции.

**Обоснование**: в исторических данных не всегда известны все имена человека. Пустое значение отражает неопределённость, а не ошибку.

### 6.2. Неверные типы значений

**Сценарий**: свойство P1 is identified by связывает Person с Literal вместо Resource класса E41 Appellation.

**Поведение**: проектор возвращает ошибку с кодом `CodeInvalid` и сообщением о несовместимом типе значения.

**Пример**:
```go
// Resource имеет P1 → Literal("Иван", "xsd:string", "")
// Ожидалось: URI ссылка на Resource класса E41 Appellation
// Результат: ошибка "P1 должен ссылаться на E41 Appellation, а не на Literal"
```

**Примечание**: E41 Appellation — это отдельный CRM-ресурс, который содержит строковое содержимое через P190 "has symbolic content", но не является прямым строковым значением.

### 6.3. Несколько значений одного свойства

**Сценарий**: свойство имеет несколько значений — несколько ссылок на linked Resources или несколько Literal.

**Поведение зависит от кардинальности поля проекции**:

1. **Множественные поля** (`names` (P1), `parents` (P152), `participants` (P11), `types` (P2)): извлекаются все значения, порядок сохраняется как в исходном Resource. Проектор разрешает каждую ссылку на linked Resource и извлекает его данные.

2. **Одиночные поля** (`birthEvent` (P98i), `deathEvent` (P100i), `timeSpan` (P4)): при нескольких значениях свойства возвращается ошибка `CodeInvalid`. Неявный выбор первого значения с отбрасыванием остальных не допускается — молчаливая потеря данных недопустима.

**Пример** (множественное поле P1):
```go
// Resource имеет:
// P1 → URI("urn:hdm:resource:<uuid1>") // ссылка на Appellation1
// P1 → URI("urn:hdm:resource:<uuid2>") // ссылка на Appellation2
// P1 → URI("urn:hdm:resource:<uuid3>") // ссылка на Appellation3
// Результат: names = [Appellation{...}, Appellation{...}, Appellation{...}]
// Каждая Appellation содержит данные из соответствующего linked Resource
```

**Квалификации литералов (P190, P79, P80)**: модель проекции использует строковые поля, поэтому при нескольких значениях сохраняется первое (§3.1, §3.2). Для P190 это ограничение минимальной проекции: в CIDOC CRM 7.1.3 P190 допускает несколько значений (количественная характеристика: many to many).

**Примечание**: ошибка проекции P190/P79/P80 (например, первое значение не является `semantic.Literal`) — это ограничение минимальной проекции (строковое поле), а не вердикт о валидности исходного графа Resource в терминах CRM. Проекция не является CRM-валидатором (§6.4.1): она извлекает данные и возвращает ошибку, если не может представить их в типизированной модели.

### 6.4. Несколько CRM-классов у ресурса

**Сценарий**: Resource имеет классы `crm:E21_Person` и `crm:E74_Group`.

**Поведение**: ProjectPerson успешна, если есть хотя бы один из требуемых классов. Multiple instantiation поддерживается.

**Проверка**:
```go
if !r.HasClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")) {
    return nil, domainerrors.New(domainerrors.CodeInvalid, "Resource не является Person")
}
```

**Примечание**: в минимальной проекции проверяется только основной класс. Расширенная валидация (проверка подклассов) — в последующих итерациях.

**Примечание о P11 и Actor**: свойство P11 "had participant" связывает Event с E39 Actor, а не с E21 Person. Это более широкий класс, включающий как Person, так и Group (E74). В минимальной проекции participants извлекаются как []ActorRef (ссылки на E39), а не как []PersonRef. Для первого прототипа проверяется только наличие класса `crm:E39_Actor` через `HasClass()`. Проверка подклассов (E21 Person, E74 Group) не выполняется — см. §6.4.1.

### 6.4.1. Валидация связанных ресурсов

**Правила валидации классов для linked Resources**:

| Тип ссылки | Ожидаемый класс | Проверка |
|------------|------------------|----------|
| `Appellation` (P1) | E41 Appellation | Проверяется `HasClass("crm:E41_Appellation")` |
| `birthEvent` (P98i) | E67 Birth | Проверяется `HasClass("crm:E67_Birth")` |
| `deathEvent` (P100i) | E69 Death | Проверяется `HasClass("crm:E69_Death")` |
| `parents` (P152) | E21 Person | Проверяется `HasClass("crm:E21_Person")` |
| `participants` (P11) | E39 Actor | Проверяется `HasClass("crm:E39_Actor")` |
| `types` (P2) | E55 Type | Проверяется `HasClass("crm:E55_Type")` |
| `timeSpan` (P4) | E52 Time-Span | Проверяется `HasClass("crm:E52_Time-Span")` |

**Иерархия CRM и multiple instantiation**:
- В CIDOC CRM объект может одновременно принадлежать нескольким классам (multiple instantiation).
- E21 Person и E74 Group являются подклассами E39 Actor.
- Для первого прототипа при проверке `ActorRef` проверяется только наличие класса `crm:E39_Actor` через `HasClass()`. Проверка подклассов не выполняется — это упрощение, которое может быть расширено в последующих итерациях.

**Минимальные проверки без SHACL**:
- Проверка класса через `r.HasClass(expectedClassURI)` — достаточна для прототипа.
- Не требуется полноценная CRM-валидация или SHACL-проверка.
- Не проверяется допустимость свойств для конкретного класса (это задача следующего этапа).

### 6.5. Наличие неизвестных свойств

**Сценарий**: Resource имеет свойство `crm:PXXX` (неизвестное свойство).

**Поведение**: неизвестные свойства игнорируются проектором. Они остаются в Resource, но не извлекаются в типизированную структуру.

**Обоснование**: проекция извлекает только известные поля. неизвестные свойства не теряются в Resource, но и не блокируют проекцию.

### 6.6. Связанные ресурсы не найдены

**Сценарий**: Person имеет P152 hasParent → URI, но соответствующий Resource отсутствует в графе.

**Поведение**: проектор возвращает ошибку с кодом `CodeNotFound` и сообщением об отсутствующем ресурсе.

**Обоснование**: в первом прототипе принимается решение всегда возвращать ошибку при отсутствии связанного ресурса. Это гарантирует целостность данных и упрощает отладку. Альтернатива (пропуск отсутствующих ссылок с логированием предупреждения) обсуждается в §9.4 и откладывается до получения опыта эксплуатации.

### 6.7. Поведение при nil Resource и nil Resolver

**Сценарий**: ProjectPerson или ProjectEvent вызывается с `nil` Resource или `nil` Resolver.

**Поведение**:
- `nil` Resource → ошибка `CodeInvalid` с сообщением "Resource не может быть nil".
- `nil` Resolver → ошибка `CodeInvalid` с сообщением "Resolver не может быть nil".

**Обоснование**: явная проверка nil-значений предотвращает паники и делает ошибки понятными. Resolver обязателен для ProjectPerson и ProjectEvent независимо от наличия linked Resources в текущем Resource.

### 6.8. Некорректная внутренняя URI-ссылка

**Сценарий**: свойство содержит URI вида `urn:hdm:resource:invalid-uuid` или не-внутренний URI.

**Поведение**: проектор возвращает ошибку `CodeInvalid` с сообщением о некорректном формате URI.

**Проверка**: используется `semantic.IsInternalRef(uri)` для валидации формата. Если URI не является валидной внутренней ссылкой — ошибка.

**Пример**:
```go
// Свойство содержит: URI("urn:hdm:resource:not-a-uuid")
// Результат: ошибка "некорректный формат внутренней URI-ссылки"
```

---

## 7. Связь проекции с исходным Resource

### 7.1. Сохранение идентичности

**Принцип**: проекция является **снимком состояния Resource на момент создания**. Проектция не содержит ссылок на исходный Resource и не обновляется автоматически при его изменении.

```go
type Person struct {
    id identity.ID  // тот же ID, что и у Resource на момент проекции
    // ...
}
```

**Следствие**: 
- Проектция фиксирует состояние Resource в момент вызова ProjectPerson/ProjectEvent.
- Изменения исходного Resource после создания проекции **не отражаются** в уже созданной проекции.
- Для получения актуальных данных требуется повторная проекция.

### 7.2. Семантика проекции как снимка

**Модель**: проекция — это иммутабельный снимок (snapshot) состояния Resource.

**Поведение**:
1. Проектция создаётся один раз через ProjectPerson/ProjectEvent.
2. После создания проекция не изменяется.
3. Изменения исходного Resource не влияют на существующую проекцию.
4. Для получения актуальных данных требуется повторный вызов проектора.

**Обоснование**: 
- Упрощает прототип — не требует механизмов синхронизации.
- Позволяет проверить гипотезу DEV-003 §9.2 без сложной инфраструктуры.
- соответствующий паттерн "read-only projection" в Event Sourcing.

**Ограничение**: при изменяемых данных в приложении может потребоваться механизм инвалидации или перепроецирования. Это выходит за рамки DEV-005 и требует отдельного архитектурного решения.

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
r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person"))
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
r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person"))

// P1 is identified by → ссылка на Appellation Resource
appellationRes, _ := semantic.New()
appellationRes.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation"))
nameLit, _ := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
appellationRes.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content"), nameLit)

// Ссылка на Appellation использует его фактический ID
appellationRef := semantic.NewURIRef(appellationRes.ID())
r.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"), appellationRef)

// Регистрация linked Resource в Resolver.
// InMemoryResolver.Add возвращает error: отклоняет nil Resource
// и Resource с нулевым ID.
if err := resolver.Add(&appellationRes); err != nil {
    // обработка ошибки регистрации
}

// P98i "was born" → ссылка на Birth Event
birthRes, _ := semantic.New()
birthRes.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth"))

// Ссылка на Birth Event использует его фактический ID
birthRef := semantic.NewURIRef(birthRes.ID())
r.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98i_was_born"), birthRef)

// Регистрация linked Resource в Resolver
if err := resolver.Add(&birthRes); err != nil {
    // обработка ошибки регистрации
}

// Результат (требуется Resolver для разрешения linked Resources):
// Person {
//   id: r.ID(),
//   names: [Appellation{id: appellationRes.ID(), value: "Иван", ...}],
//   birthEvent: &EventRef{id: birthRes.ID()},
// }
```

### 8.2. Ошибка: неверный класс

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")) // не E21 Person

// Результат:
// ProjectPerson(r, resolver) → ошибка "Resource не является Person"
```

### 8.3. Ошибка: некорректный тип значения

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person"))

// P1 → Literal вместо ссылки на E41 Appellation
wrongLit, _ := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
r.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"), wrongLit)

// Результат:
// ProjectPerson(r, resolver) → ошибка "P1 должен ссылаться на E41 Appellation, а не на Literal"
```

### 8.4. Успешная проекция Event

**Входные данные**:
```go
r, _ := semantic.New()
r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event"))

// P2 has type → ссылка на E55 Type instance
// Сначала создаём E41 Appellation для имени типа
typeAppellation, _ := semantic.New()
typeAppellation.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation"))
typeLabel, _ := semantic.NewLiteral("Битва", semantic.URI("xsd:string"), "")
typeAppellation.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content"), typeLabel)

// Создаём E55 Type instance и связываем с Appellation через P1
typeRes, _ := semantic.New()
typeRes.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E55_Type"))
typeRes.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"), semantic.NewURIRef(typeAppellation.ID()))

// Ссылка на E55 Type использует его фактический ID
typeRef := semantic.NewURIRef(typeRes.ID())
r.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P2_has_type"), typeRef)

// Регистрация linked Resources в Resolver
if err := resolver.Add(&typeAppellation); err != nil {
    // обработка ошибки регистрации
}
if err := resolver.Add(&typeRes); err != nil {
    // обработка ошибки регистрации
}

// P4 has time-span → ссылка на E52 Time-Span
timespanRes, _ := semantic.New()
timespanRes.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E52_Time-Span"))
beginQual, _ := semantic.NewLiteral("1812", semantic.URI("xsd:string"), "")
timespanRes.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P79_beginning_is_qualified_by"), beginQual)
endQual, _ := semantic.NewLiteral("1812", semantic.URI("xsd:string"), "")
timespanRes.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P80_end_is_qualified_by"), endQual)

// Ссылка на Time-Span использует его фактический ID
timespanRef := semantic.NewURIRef(timespanRes.ID())
r.AddProp(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P4_has_time-span"), timespanRef)

// Регистрация linked Resource в Resolver
if err := resolver.Add(&timespanRes); err != nil {
    // обработка ошибки регистрации
}

// Результат (требуется Resolver):
// Event {
//   id: r.ID(),
//   types: [semantic.NewURIRef(typeRes.ID())], // ссылка на E55 Type instance
//   timeSpan: &TimeSpan{id: timespanRes.ID(), beginQualification: "1812", endQualification: "1812"},
// }
```

---

## 9. Открытые вопросы и компромиссы

### 9.1. Разрешение связанных ресурсов

**Проблема**: проекция Person требует разрешения linked Resources (Appellation, Birth, Death) по внутреннему ID.

**Минимальный механизм**:

```go
// Resolver предоставляет доступ к linked Resources по ID.
type Resolver interface {
    // Resolve возвращает Resource по ID или ошибку CodeNotFound.
    Resolve(id identity.ID) (*semantic.Resource, error)
}

// InMemoryResolver — простая реализация для прототипа.
type InMemoryResolver struct {
    resources map[identity.ID]*semantic.Resource
}

func NewInMemoryResolver() *InMemoryResolver {
    return &InMemoryResolver{
        resources: make(map[identity.ID]*semantic.Resource),
    }
}

// Add регистрирует Resource в Resolver: отклоняет nil Resource
// и Resource с нулевым ID (ошибка CodeInvalid).
func (r *InMemoryResolver) Add(res *semantic.Resource) error {
    if res == nil {
        return domainerrors.New(domainerrors.CodeInvalid, "Resolver.Add: Resource не может быть nil")
    }
    if res.ID().IsZero() {
        return domainerrors.New(domainerrors.CodeInvalid, "Resolver.Add: Resource не имеет валидного ID")
    }
    r.resources[res.ID()] = res
    return nil
}

func (r *InMemoryResolver) Resolve(id identity.ID) (*semantic.Resource, error) {
    res, ok := r.resources[id]
    if !ok {
        return nil, domainerrors.New(domainerrors.CodeNotFound, "resource не найден")
    }
    return res, nil
}
```

**Интеграция с проекторами**:

```go
func ProjectPerson(r *semantic.Resource, resolver Resolver) (*Person, error) {
    // ... валидация класса ...
    
    // P1 is identified by → разрешить каждую ссылку
    appellationRefs := r.Props(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by"))
    for _, ref := range appellationRefs {
        uri, ok := ref.(semantic.URI)
        if !ok {
            return nil, domainerrors.New(domainerrors.CodeInvalid, "P1 должен быть URI")
        }
        // Извлечь ID из URI и разрешить Resource
        appResource, err := resolveByID(resolver, uri)
        if err != nil {
            return nil, err
        }
        // Проецировать Appellation
        // ...
    }
}
```

**Преимущества**:
1. Минимальный интерфейс — только Resolve(id).
2. Не требует полноценного Repository или графового движка.
3. Позволяет тестировать проекции с InMemoryResolver.

**Ограничения**:
1. Resolver должен предоставляться вызывающим кодом.
2. Для распределённых графов может потребоваться более сложная реализация.

**Примечание о циклических ссылках**: в первом прототипе проекции возвращают только ссылки на ID связанных ресурсов (PersonRef, EventRef, ActorRef), а не вложенные проекции. Циклические ссылки не вызывают рекурсию и не требуют защиты в минимальной проекции. Если позже понадобится вложенная проекция, механизм защиты циклов будет добавлен отдельно.

### 9.2. Валидация CRM-ограничений

**Вопрос**: должна ли проекция проверять допустимость свойств для класса?

**Пример**: может ли E21 Person иметь свойство P4 hasTimeSpan (обычно для Event)?

**Варианты**:
1. Игнорировать неизвестные свойства (DEV-005 рекомендация для минимальной проекции).
2. Валидировать через SHACL.
3. Ручные валидаторы для каждого класса.

**Компромисс**: минимальная проекция игнорирует неизвестные свойства. Полная валидация — в последующих итерациях (§9.7 DEV-003).

### 9.3. Рекурсивная проекция (решено в Fix 002)

**Решение**: для первого прототипа проекции возвращают только ссылки на ID связанных ресурсов (PersonRef, EventRef, ActorRef), без рекурсивного вложения. Рекурсивная проекция отложена до отдельной итерации с продуманной защитой от циклов.

### 9.4. Отсутствующие ссылки (решено в Fix 003)

**Решение**: для первого прототипа сохраняется CodeNotFound при отсутствии связанного Resource. Пропуск ссылок — потенциальное улучшение для последующих итераций, но текущий выбор — ошибка для гарантии целостности данных.

### 9.5. Zero-value Resource

**Вопрос**: должна ли проекция проверять `r.ID().IsZero()`?

**Ответ**: да, это доменная валидность. Go zero-value безопасность не гарантирует валидный UUIDv7.

---

## 10. Критерии успешности прототипа

### 10.1. Функциональные критерии

1. **ProjectPerson** успешно извлекает Person из Resource с классом E21.
2. **ProjectEvent** успешно извлекает Event из Resource с классом E5.
3. Ошибки возвращаются при отсутствии класса.
4. Несколько значений свойства извлекаются корректно.
5. Связанные ресурсы извлекаются как ссылки на ID (без рекурсивного вложения в первом прототипе).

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

> **Статус (2026-12-22)**: прототип реализован — структуры `Person`, `Event` и проекторы `ProjectPerson`/`ProjectEvent` существуют в `internal/domain`. План ниже сохранён как исходный и не переписывается задним числом.

### 11.1. Итерация 1: Базовые проекции

**Scope**:
- Реализовать `Person` и `Event` структуры.
- Реализовать `ProjectPerson` и `ProjectEvent`.
- Unit-тесты: успешная проекция, ошибка при неверном классе.

**Критерий завершения**: тесты проходят, проекции извлекают данные.

### 11.2. Итерация 2: Вспомогательные функции

**Scope**:
- Реализовать `extractAppellations`, `extractTimeSpan`, `extractEventRef`, `extractPersonRefs`, `extractActorRefs`.
- Обработка нескольких значений свойств.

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
3. Ссылки на ID связанных ресурсов вместо рекурсивного вложения (первый прототип).
4. Проверка доменной валидности (UUIDv7) в проекторах.
5. Валидация типов связанных ресурсов (§6.4.1): минимальные проверки без SHACL.
6. CodeNotFound при отсутствии связанных ресурсов (§9.4).

**Следующий шаг**: проверка гипотезы DEV-003 §9.2 (эксперимент 2). Прототип проекций реализован (§11).