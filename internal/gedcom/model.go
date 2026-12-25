package gedcom

// Модель исходного дерева GEDCOM 5.5.1 (DEV-007 §4.1; спецификация §3.1–§3.5).
//
// Дерево — неизменяемый снимок передачи: значения, структура, порядок,
// XREF и номера строк сохраняются без нормализации. Raw — аварийный резерв
// для строк, которые нельзя представить обычным Node (DEV-007 §4.1 п.1–3).

// Document — разобранный transmission GEDCOM 5.5.1 (DEV-007 §4.1).
type Document struct {
	Head    Head        // HEAD-оболочка передачи (спецификация §3.5.1)
	Records []Node      // все level-0 записи, в исходном порядке (спецификация §3.2)
	Stray   []StrayLine // строки вне записей и аварийные строки (спецификация §2.6)
	Index   XRefIndex   // XREF-индекс области события импорта (спецификация §4.1)
}

// Node — узел GEDCOM: одна строка и её поддерево.
type Node struct {
	Level     int      // уровень строки (0–99; вне диапазона — аномалия, спецификация §2.1)
	Tag       string   // тег как в файле (регистр сохранён)
	Value     string   // значение строки после декодирования (для pointer'ов — вместе с обрамляющими @); при сбое декодирования пусто — байты в Raw
	XRef      string   // XREF_ID без обрамляющих @ (спецификация §4.5): заголовок записи или ссылка; иначе пуст
	Children  []Node   // дочерние узлы: исходный порядок и повторы (спецификация §2.2)
	Line      int      // номер строки в исходнике (1-based)
	Anomalies []string // маркеры структурных аномалий узла (спецификация §2.6)
	Raw       []byte   // исходные байты строки до декодирования, без терминатора; заполняется только в аварийных случаях, иначе nil
}

// StrayLine — строка, помещённая в служебную часть: вне записи или
// структурно не разобранная (DEV-007 §4.1; спецификация §2.6).
// Пустые строки-разделители в дерево и Stray не входят (спецификация §2.6).
type StrayLine struct {
	Line   int    // номер строки в исходнике (1-based)
	Value  string // строка после декодирования; при сбое декодирования пусто — байты в Raw
	Raw    []byte // исходные байты строки до декодирования, без терминатора; в нормальном случае nil
	Reason string // маркер аномалии строки: undecodable, structurally invalid, outside record
}

// Head — транспортная оболочка HEAD (спецификация §3.5.1): CHAR (обязателен),
// ветка SOUR целиком, GEDC (VERS, FORM). Прочее содержимое HEAD в состав
// B-FULL не входит и в дерево не сохраняется.
type Head struct {
	Char     string // HEAD.CHAR (значение как в файле)
	Sour     *Node  // ветка HEAD.SOUR целиком; nil если SOUR отсутствует
	GedcVers string // HEAD.GEDC.VERS
	GedcForm string // HEAD.GEDC.FORM
}

// XRefIndex — XREF-индекс области события импорта (спецификация §4.1).
// Индексируются только валидные XREF_ID level-0 записей; дубликаты
// сохраняются все в исходном порядке.
type XRefIndex struct {
	byID map[string][]*Node
}

// ResolveStatus — результат разрешения XREF_ID (DEV-007 §4.1).
type ResolveStatus int

const (
	// ResolveOK — уникальная запись: ссылка разрешена.
	ResolveOK ResolveStatus = iota
	// ResolveNotFound — XREF_ID вне области: записей нет.
	ResolveNotFound
	// ResolveAmbiguous — дубликат XREF_ID: записей несколько.
	ResolveAmbiguous
)

// Resolve разрешает XREF_ID в узлы level-0 записей в исходном порядке.
// Неоднозначная ссылка никогда не разрешается выбором первой записи:
// возвращаются все узлы дубликата (DEV-007 §4.1).
func (ix XRefIndex) Resolve(xref string) (ResolveStatus, []*Node) {
	nodes := ix.byID[xref]
	switch len(nodes) {
	case 0:
		return ResolveNotFound, nil
	case 1:
		return ResolveOK, nodes
	}
	return ResolveAmbiguous, nodes
}
