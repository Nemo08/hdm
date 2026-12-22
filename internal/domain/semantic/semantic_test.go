package semantic_test

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

func TestNewCreatesResource(t *testing.T) {
	r, err := semantic.New()
	if err != nil {
		t.Fatalf("New() вернул неожиданную ошибку: %v", err)
	}
	if r.ID().IsZero() {
		t.Fatal("New() создал Resource с нулевым ID")
	}
}

// Сценарий 1: несколько классов у одного ресурса (multiple instantiation)
func TestMultipleClasses(t *testing.T) {
	r, _ := semantic.New()

	if err := r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	if err := r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E70_Thing")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}

	classes := r.Classes()
	if len(classes) != 2 {
		t.Fatalf("ожидалось 2 класса, получено %d", len(classes))
	}
	if !r.HasClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")) {
		t.Fatal("HasClass() не нашёл E21_Person")
	}
	if !r.HasClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E70_Thing")) {
		t.Fatal("HasClass() не нашёл E70_Thing")
	}
}

// Сценарий 2: несколько значений одного свойства
func TestMultipleValues(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	lit1, _ := semantic.NewLiteral("Иван", semantic.URI("xsd:string"), "")
	lit2, _ := semantic.NewLiteral("Иван Петров", semantic.URI("xsd:string"), "")

	if err := r.AddProp(pred, lit1); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	if err := r.AddProp(pred, lit2); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms := r.Props(pred)
	if len(terms) != 2 {
		t.Fatalf("ожидалось 2 значения, получено %d", len(terms))
	}
}

// Сценарий 3: ссылки между ресурсами
func TestResourceReferences(t *testing.T) {
	r1, _ := semantic.New()
	r2, _ := semantic.New()

	ref := semantic.NewURIRef(r2.ID())
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P152_has_parent")

	if err := r1.AddProp(pred, ref); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms := r1.Props(pred)
	if len(terms) != 1 {
		t.Fatalf("ожидалось 1 значение, получено %d", len(terms))
	}
	if terms[0] != semantic.Term(ref) {
		t.Fatal("ссылка не сохранена корректно")
	}
}

// Сценарий 4: литералы с datatype
func TestLiteralWithDatatype(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P3_has_note")

	lit, err := semantic.NewLiteral("Примечание", semantic.URI("xsd:string"), "")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}

	if err := r.AddProp(pred, lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms := r.Props(pred)
	if len(terms) != 1 {
		t.Fatalf("ожидалось 1 значение, получено %d", len(terms))
	}

	l, ok := terms[0].(semantic.Literal)
	if !ok {
		t.Fatal("значение не является Literal")
	}
	if l.Value() != "Примечание" {
		t.Fatalf("неожиданное значение: %q", l.Value())
	}
	if l.Datatype() != semantic.URI("xsd:string") {
		t.Fatalf("неожиданный datatype: %q", l.Datatype())
	}
}

// Сценарий 5: литералы с language
func TestLiteralWithLanguage(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P3_has_note")

	lit, err := semantic.NewLiteral("Note", semantic.URI(""), "en")
	if err != nil {
		t.Fatalf("NewLiteral() вернул ошибку: %v", err)
	}

	if err := r.AddProp(pred, lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms := r.Props(pred)
	l, ok := terms[0].(semantic.Literal)
	if !ok {
		t.Fatal("значение не является Literal")
	}
	if l.Language() != "en" {
		t.Fatalf("неожиданный language: %q", l.Language())
	}
}

// Сценарий 6: различие между отсутствующим свойством и свойством с несколькими значениями
func TestMissingPropVsMultipleValues(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	// Свойство отсутствует
	terms := r.Props(pred)
	if terms != nil {
		t.Fatal("Props() для отсутствующего свойства должен вернуть nil")
	}

	// Добавляем одно значение
	lit, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")
	if err := r.AddProp(pred, lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms = r.Props(pred)
	if len(terms) != 1 {
		t.Fatalf("ожидалось 1 значение, получено %d", len(terms))
	}

	// Добавляем второе значение
	lit2, _ := semantic.NewLiteral("Test2", semantic.URI("xsd:string"), "")
	if err := r.AddProp(pred, lit2); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms = r.Props(pred)
	if len(terms) != 2 {
		t.Fatalf("ожидалось 2 значения, получено %d", len(terms))
	}
}

// Сценарий 7: дубликаты классов
func TestAddClassNoDuplicate(t *testing.T) {
	r, _ := semantic.New()
	uri := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")

	if err := r.AddClass(uri); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}
	if err := r.AddClass(uri); err != nil {
		t.Fatalf("AddClass() вернул ошибку при повторном добавлении: %v", err)
	}

	classes := r.Classes()
	if len(classes) != 1 {
		t.Fatalf("класс задублировался: %d классов", len(classes))
	}
}

// Сценарий 8: дубликаты значений
func TestAddPropNoDuplicate(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	lit, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")

	if err := r.AddProp(pred, lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	if err := r.AddProp(pred, lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку при повторном добавлении: %v", err)
	}

	terms := r.Props(pred)
	if len(terms) != 1 {
		t.Fatalf("значение задублировалось: %d значений", len(terms))
	}
}

// Сценарий 9: копии при возврате
func TestClassesReturnsCopy(t *testing.T) {
	r, _ := semantic.New()
	if err := r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")); err != nil {
		t.Fatalf("AddClass() вернул ошибку: %v", err)
	}

	classes := r.Classes()
	classes[0] = semantic.URI("modified")

	// Внутреннее состояние не должно измениться
	if !r.HasClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")) {
		t.Fatal("изменение полученного slice повлияло на Resource")
	}
}

func TestPropsReturnsCopy(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")
	lit, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")
	if err := r.AddProp(pred, lit); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	terms := r.Props(pred)
	terms[0] = nil

	// Внутреннее состояние не должно измениться
	terms2 := r.Props(pred)
	if terms2[0] != semantic.Term(lit) {
		t.Fatal("изменение полученного slice повлияло на Resource")
	}
}

// Сценарий 10: удаление последнего значения
func TestRemovePropDeletesKey(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	lit1, _ := semantic.NewLiteral("Test1", semantic.URI("xsd:string"), "")
	lit2, _ := semantic.NewLiteral("Test2", semantic.URI("xsd:string"), "")

	if err := r.AddProp(pred, lit1); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}
	if err := r.AddProp(pred, lit2); err != nil {
		t.Fatalf("AddProp() вернул ошибку: %v", err)
	}

	// Удаляем первое значение
	r.RemoveProp(pred, lit1)
	terms := r.Props(pred)
	if len(terms) != 1 {
		t.Fatalf("ожидалось 1 значение после удаления, получено %d", len(terms))
	}

	// Удаляем второе значение — ключ должен удалиться
	r.RemoveProp(pred, lit2)
	terms = r.Props(pred)
	if terms != nil {
		t.Fatal("Props() должна вернуть nil после удаления последнего значения")
	}
}

// Сценарий 11: IsInternalRef
func TestIsInternalRef(t *testing.T) {
	id, _ := identity.New()
	validRef := semantic.NewURIRef(id)

	// Валидная внутренняя ссылка
	if !semantic.IsInternalRef(validRef) {
		t.Fatal("IsInternalRef() должен вернуть true для валидной внутренней ссылки")
	}

	// Malformed internal IRI (префикс есть, но UUID некорректен)
	malformed := semantic.URI("urn:hdm:resource:not-a-uuid")
	if semantic.IsInternalRef(malformed) {
		t.Fatal("IsInternalRef() должен вернуть false для malformed internal IRI")
	}

	// Внешний URI с UUIDv7 в другой схеме
	external := semantic.URI("urn:uuid:" + id.String())
	if semantic.IsInternalRef(external) {
		t.Fatal("IsInternalRef() должен вернуть false для внешнего URI")
	}

	// Внешний URI без отношения к HDM
	otherExternal := semantic.URI("http://example.org/resource/123")
	if semantic.IsInternalRef(otherExternal) {
		t.Fatal("IsInternalRef() должен вернуть false для внешнего URI")
	}
}

// Сценарий 12: AddProp с nil
func TestAddPropNilTerm(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	err := r.AddProp(pred, nil)
	if err == nil {
		t.Fatal("AddProp() с nil term должен вернуть ошибку")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидалась ошибка с кодом %q, получено: %v", domainerrors.CodeInvalid, err)
	}
}

// Fix 001: AddProp с typed nil (указатель на Literal)
func TestAddPropTypedNil(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	var typedNil *semantic.Literal
	err := r.AddProp(pred, typedNil)
	if err == nil {
		t.Fatal("AddProp() с typed nil (*Literal) должен вернуть ошибку")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидалась ошибка с кодом %q, получено: %v", domainerrors.CodeInvalid, err)
	}
}

// Fix 001: AddProp с указателем на Literal
func TestAddPropPointerLiteral(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	lit, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")
	pointer := &lit

	err := r.AddProp(pred, pointer)
	if err == nil {
		t.Fatal("AddProp() с *Literal должен вернуть ошибку")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидалась ошибка с кодом %q, получено: %v", domainerrors.CodeInvalid, err)
	}
}

// Fix 002: Zero-value Resource — AddProp не паникует
func TestZeroValueResourceAddProp(t *testing.T) {
	var r semantic.Resource
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	lit, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")
	err := r.AddProp(pred, lit)
	if err != nil {
		t.Fatalf("AddProp() на zero-value Resource не должен возвращать ошибку: %v", err)
	}

	terms := r.Props(pred)
	if len(terms) != 1 {
		t.Fatalf("ожидалось 1 значение, получено %d", len(terms))
	}
}

// Fix 002: Zero-value Resource — AddClass работает
func TestZeroValueResourceAddClass(t *testing.T) {
	var r semantic.Resource

	err := r.AddClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person"))
	if err != nil {
		t.Fatalf("AddClass() на zero-value Resource не должен возвращать ошибку: %v", err)
	}

	if !r.HasClass(semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")) {
		t.Fatal("HasClass() не нашёл класс после AddClass на zero-value Resource")
	}
}

// Сценарий 13: пустые URI
func TestAddClassEmptyURI(t *testing.T) {
	r, _ := semantic.New()

	err := r.AddClass(semantic.URI(""))
	if err == nil {
		t.Fatal("AddClass() с пустым URI должен вернуть ошибку")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидалась ошибка с кодом %q, получено: %v", domainerrors.CodeInvalid, err)
	}
}

func TestAddPropEmptyPredicate(t *testing.T) {
	r, _ := semantic.New()
	lit, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")

	err := r.AddProp(semantic.URI(""), lit)
	if err == nil {
		t.Fatal("AddProp() с пустым predicate должен вернуть ошибку")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидалась ошибка с кодом %q, получено: %v", domainerrors.CodeInvalid, err)
	}
}

// Дополнительный тест: Literal с datatype и language одновременно
func TestNewLiteralDatatypeAndLanguageConflict(t *testing.T) {
	_, err := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "en")
	if err == nil {
		t.Fatal("NewLiteral() с datatype и language одновременно должен вернуть ошибку")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидалась ошибка с кодом %q, получено: %v", domainerrors.CodeInvalid, err)
	}
}

// Дополнительный тест: Literals с разными datatype/language не дублируются
func TestLiteralEquality(t *testing.T) {
	r, _ := semantic.New()
	pred := semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")

	lit1, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")
	lit2, _ := semantic.NewLiteral("Test", semantic.URI("xsd:string"), "")
	lit3, _ := semantic.NewLiteral("Test", semantic.URI("xsd:date"), "")
	lit4, _ := semantic.NewLiteral("Test", semantic.URI(""), "en")

	// lit1 и lit2 равны
	if err := r.AddProp(pred, lit1); err != nil {
		t.Fatal(err)
	}
	if err := r.AddProp(pred, lit2); err != nil {
		t.Fatal(err)
	}
	if len(r.Props(pred)) != 1 {
		t.Fatal("литералы с одинаковыми значениями должны считаться равными")
	}

	// lit3 отличается datatype
	if err := r.AddProp(pred, lit3); err != nil {
		t.Fatal(err)
	}
	if len(r.Props(pred)) != 2 {
		t.Fatal("литералы с разными datatype должны считаться разными")
	}

	// lit4 отличается language
	if err := r.AddProp(pred, lit4); err != nil {
		t.Fatal(err)
	}
	if len(r.Props(pred)) != 3 {
		t.Fatal("литералы с разными language должны считаться разными")
	}
}
