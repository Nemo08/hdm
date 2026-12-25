package gedcom

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Nemo08/hdm/internal/diagnostics"
)

// Внутренний механизм построения исходного дерева из декодированных строк
// (DEV-008 / S1.1.a–S1.1.b; DEV-007 §4.1; спецификация gedcom-mapping §2–§3,
// §7.1–§7.2).
//
// Границы итераций S1.1.a–S1.1.b: построение Document (записи, иерархия,
// XRef, Stray, аномалии), XRefIndex валидных XREF_ID level-0 записей (§4.1)
// и диагностика категорий 1 (синтаксис строки), 4 (ссылки) и 5 (структура).
// Вне области: LogicalValue (S1.1.c), интеграция с декодером и публичный
// Parse (S1.1.d), диагностика категории 7 (S1.1.e).
//
// Ограничение S1.1.a (нормативный разрыв с DEV-007 §4.1 п.1–2 / §4.3):
// дерево строится строго из []decodedLine, а инвариант decodedLine
// (decode.go) запрещает дублировать байты корректно декодированных строк
// (raw == nil). Поэтому для декодированных, но аномальных строк сохраняются
// Value и Line, а Raw остаётся nil; исходные байты таких строк станут
// доступны только после расширения конвейера (зона S1.1.d). Непрозрачные
// (не декодированные) строки сохраняют Raw в полном объёме.

// Маркеры аномалий узлов (Node.Anomalies). Формат маркеров — деталь S1.1
// (DEV-007 §4.1); набор согласован с «structurally invalid»
// (спецификация §2.6, пример 15).
const (
	anomalyMissingTag = "missing tag"  // уровень есть, тег отсутствует (§2.6).
	anomalyLevelSkip  = "level skip"   // пропуск уровней (§2.2).
	anomalyBadXRef    = "invalid xref" // XREF/pointer с некорректным содержимым (§2.6).
)

// Reasons — значения StrayLine.Reason (модель §2.6; DEV-007 §4.1).
const (
	reasonUndecodable = "undecodable"          // сбой декодирования в кодировку потока.
	reasonStructural  = "structurally invalid" // строка не разобрана по грамматике §2.1.
	reasonOutside     = "outside record"       // строка вне записи (до первой level-0 / после TRLR).
)

// maxXRefIDLen — предел длины идентификатора XREF: §2.3 требует максимум
// 22 символа вместе с обрамляющими знаками '@', то есть 20 символов внутри.
// Символы — кодовые точки Unicode, а не байты UTF-8.
const maxXRefIDLen = 20

// buildDocument строит Document из декодированных строк передачи и
// диагностику категорий 1, 4 и 5 (DEV-007 §4.1, §7.3; спецификация §2–§3,
// §7.1–§7.2). XRefIndex и диагностика категории 4 строятся после дерева:
// разрешение ссылок требует полного индекса (опережающие ссылки), поэтому
// итоговая диагностика сортируется стабильно по номеру строки.
// Входные строки не изменяются. Публичный Parse (декодер + дерево) — S1.1.d;
// функция приватная и не является публичным контрактом пакета.
func buildDocument(lines []decodedLine) (*Document, []diagnostics.Item) {
	b := &treeBuilder{}
	for _, ln := range lines {
		b.process(ln)
	}
	b.closeRoot() // завершает HEAD-оболочку и сбрасывает контекст.
	doc := b.result()
	b.indexXRefs(doc)          // XRefIndex и предупреждения дубликатов (§4.1).
	b.checkUnresolvedRefs(doc) // предупреждения о неразрешённых ссылках (§4.4).
	// Диагностика категорий 1 и 5 накапливалась в порядке строк исходника;
	// стабильная сортировка вставляет категорию 4 без изменения их порядка.
	slices.SortStableFunc(b.diags, func(x, y diagnostics.Item) int {
		return cmp.Compare(x.Line, y.Line)
	})
	return doc, b.diags
}

// parsedLine — результат разбора одной строки по грамматике gedcom_line
// (спецификация §2.1): level + delim + [xref_ID + delim] + tag + [delim + value].
type parsedLine struct {
	level     int
	tag       string
	value     string
	xref      string   // XREF_ID без обрамляющих @ (§4.5): заголовок записи или pointer.
	invalid   bool     // строка не соответствует грамматике → служебная часть (§2.6).
	anomalies []string // маркеры аномалий узла.
}

// treeBuilder — состояние построения дерева за один проход.
type treeBuilder struct {
	diags []diagnostics.Item

	records []*buildNode // level-0 записи в исходном порядке (§3.2).
	stray   []StrayLine  // строки вне записей и аварийные строки (§2.6).
	head    Head         // HEAD-оболочка (§3.5.1).

	stack    []*buildNode // стек открытой ветки: от текущей записи (уровень 0) до самого глубокого узла.
	root     *buildNode   // текущая запись или HEAD-оболочка; nil — вне записи.
	headOpen bool         // внутри HEAD-оболочки (между «0 HEAD» и следующей level-0).
	trlr     bool         // после «0 TRLR»: все строки — вне записи (§2.6).
}

// buildNode — узел временного дерева построения. Указательная форма нужна
// для стабильности адресов при присоединении детей: Node.Children — срез
// значений, и его реаллокация перемещает элементы, тогда как *buildNode
// — независимый объект кучи. Конвертация в Node выполняется в result.
type buildNode struct {
	n        Node
	children []*buildNode
}

// newNode собирает Node из разобранной строки: уровень, тег, значение, XRef,
// номер строки и маркеры аномалий — как в файле, без нормализации (§3.2, §4.5).
func newNode(pl parsedLine, number int) Node {
	return Node{
		Level:     pl.level,
		Tag:       pl.tag,
		Value:     pl.value,
		XRef:      pl.xref,
		Line:      number,
		Anomalies: pl.anomalies,
	}
}

// process разбирает одну строку и распределяет её по дереву, служебной
// части или диагностике. Порядок проверок фиксирован инвариантом decodedLine:
// сначала непрозрачная строка (raw != nil), затем пустая строка-разделитель.
func (b *treeBuilder) process(ln decodedLine) {
	if ln.raw != nil {
		// Непрозрачная строка: байты сохранены декодером, Value пуст.
		// Диагностика категории 2 уже выдана декодированием — не дублируем.
		b.stray = append(b.stray, StrayLine{
			Line:   ln.number,
			Raw:    ln.raw,
			Reason: reasonUndecodable,
		})
		return
	}
	if ln.value == "" {
		// Пустая строка-разделитель: допустима, в дерево и Stray не входит (§2.6).
		// Категория в §2.6 не зафиксирована; отнесена к категории 1 (структура
		// строки) по определению §7.1.
		b.addWarning(diagnostics.CategorySyntax, "пустая строка-разделитель пропущена", ln.number)
		return
	}
	pl := b.parseLine(ln.value, ln.number)
	if pl.invalid {
		// Структурно неразобранная строка: сохраняется целиком в служебной
		// части с маркером, в иерархии не участвует (§2.6, пример 15).
		// Raw остаётся nil: строка декодирована (инвариант decodedLine; см.
		// ограничение S1.1.a в преамбуле файла).
		b.stray = append(b.stray, StrayLine{
			Line:   ln.number,
			Value:  ln.value,
			Reason: reasonStructural,
		})
		return
	}
	b.dispatch(ln, pl)
}

// dispatch распределяет разобранную строку: строки после TRLR — вне записи
// при любом уровне (§2.6); уровень 0 — новая запись или оболочка HEAD/TRLR;
// уровень >0 — узел иерархии либо строка вне записи.
func (b *treeBuilder) dispatch(ln decodedLine, pl parsedLine) {
	if b.trlr {
		b.outsideRecord(ln, "строка после TRLR — вне записи")
		return
	}
	if pl.level == 0 {
		b.levelZero(ln, pl)
		return
	}
	if b.root == nil {
		b.outsideRecord(ln, "строка до первой level-0 записи — вне записи")
		return
	}
	b.attach(ln, pl)
}

// levelZero обрабатывает строку уровня 0: HEAD и TRLR — транспортные
// оболочки (§3.5.1), не записи; прочие теги — начало новой записи (§3.2).
// Сравнение тегов регистронезависимо (теги GEDCOM регистронезависимы;
// та же конвенция, что в internal/importer).
func (b *treeBuilder) levelZero(ln decodedLine, pl parsedLine) {
	switch {
	case strings.EqualFold(pl.tag, "HEAD"):
		// Строка после TRLR сюда не попадает: dispatch обрабатывает её как
		// строку вне записи (§2.6) до достижения levelZero.
		b.closeRoot()
		b.headOpen = true
		b.root = &buildNode{n: newNode(pl, ln.number)}
		b.stack = []*buildNode{b.root}
	case strings.EqualFold(pl.tag, "TRLR"):
		b.closeRoot()
		b.headOpen = false
		b.trlr = true
		b.root = nil
		b.stack = nil
	default:
		b.closeRoot()
		b.headOpen = false
		rec := &buildNode{n: newNode(pl, ln.number)}
		b.records = append(b.records, rec)
		b.root = rec
		b.stack = []*buildNode{rec}
	}
}

// outsideRecord помещает строку без записи-родителя в служебную часть
// (§2.6: строка до первой level-0 записи / после TRLR; warning, категория 5).
func (b *treeBuilder) outsideRecord(ln decodedLine, msg string) {
	b.addWarning(diagnostics.CategoryStructure, msg, ln.number)
	b.stray = append(b.stray, StrayLine{
		Line:   ln.number,
		Value:  ln.value,
		Reason: reasonOutside,
	})
}

// attach присоединяет узел уровня >0 к иерархии по стеку уровней (§2.2).
// Пропуск уровней (N > уровень родителя + 1) — дефект структуры: ошибка
// категории 5, узел сохраняется с маркером аномалии и присоединяется к
// ближайшему доступному родителю (§2.2, §2.6).
func (b *treeBuilder) attach(ln decodedLine, pl parsedLine) {
	for len(b.stack) > 0 && b.stack[len(b.stack)-1].n.Level >= pl.level {
		b.stack = b.stack[:len(b.stack)-1]
	}
	if len(b.stack) == 0 {
		// Защитная ветка: для уровня >0 стек всегда содержит root (уровень 0),
		// поэтому недостижима; сохранена как защита от паники при изменениях.
		b.outsideRecord(ln, "строка без записи-родителя — вне записи")
		return
	}
	parent := b.stack[len(b.stack)-1]
	if pl.level > parent.n.Level+1 {
		b.addError(diagnostics.CategoryStructure,
			"пропуск уровней: уровень "+strconv.Itoa(pl.level)+
				" после уровня "+strconv.Itoa(parent.n.Level), ln.number)
		pl.anomalies = append(pl.anomalies, anomalyLevelSkip)
	}
	child := &buildNode{n: newNode(pl, ln.number)}
	parent.children = append(parent.children, child)
	b.stack = append(b.stack, child)
}

// closeRoot завершает текущую запись или HEAD-оболочку. Для HEAD извлекаются
// метаданные (§3.5.1); записи уже собраны в b.records. Стек сбрасывается.
func (b *treeBuilder) closeRoot() {
	if b.root != nil && b.headOpen {
		b.extractHead(b.root)
	}
	b.root = nil
	b.stack = nil
}

// parseLine разбирает декодированную строку по грамматике gedcom_line
// (спецификация §2.1): уровень, разделитель, XREF-часть, тег, значение.
// Диагнозы категории 1 добавляются сразу; invalid=true означает, что строка
// не соответствует грамматике (служебная часть, §2.6). Строка гарантированно
// не пуста (проверяется вызывающей стороной).
func (b *treeBuilder) parseLine(s string, number int) parsedLine {
	var pl parsedLine
	level, rest, ok := b.parseLevel(s, number)
	if !ok {
		pl.invalid = true
		return pl
	}
	pl.level = level

	// Разделитель после уровня обязателен (ровно один пробел, §2.1); конец
	// строки после уровня — отсутствие тега (§2.6), а не разделитель.
	if rest == "" {
		b.missingTag(&pl, number)
		return pl
	}
	if rest[0] != ' ' {
		b.addError(diagnostics.CategorySyntax, "отсутствует разделитель после уровня", number)
		pl.invalid = true
		return pl
	}
	rest = rest[1:]

	// Опциональный XREF_ID в форме xref_ID + delim (§2.1, §2.3): обрамление
	// @…@; идентификатор без обрамляющих @ хранится в Node.XRef (§4.5).
	if strings.HasPrefix(rest, "@") {
		var okXRef bool
		rest, okXRef = b.parseHeaderXRef(rest, number, &pl)
		if !okXRef {
			pl.invalid = true
			return pl
		}
	}

	b.parseTagAndValue(rest, number, &pl)
	return pl
}

// parseLevel извлекает уровень строки: 1–2 цифры без незначащих нулей,
// диапазон 0–99 (§2.1). Возвращает уровень, остаток строки и признак успеха.
func (b *treeBuilder) parseLevel(s string, number int) (int, string, bool) {
	digits := 0
	for digits < len(s) && s[digits] >= '0' && s[digits] <= '9' {
		digits++
	}
	switch {
	case digits == 0:
		b.addError(diagnostics.CategorySyntax, "уровень не является числом", number)
		return 0, "", false
	case digits > 2:
		b.addError(diagnostics.CategorySyntax, "уровень содержит более двух цифр", number)
		return 0, "", false
	case digits == 2 && s[0] == '0':
		b.addError(diagnostics.CategorySyntax, "уровень с незначащим нулём", number)
		return 0, "", false
	}
	// digits ∈ {1,2}; при двух цифрах первый символ не '0' — значение в
	// диапазоне 0–99, ошибка Atoi невозможна.
	level, _ := strconv.Atoi(s[:digits])
	return level, s[digits:], true
}

// parseTagAndValue разбирает тег и значение после XREF-части строки (§2.1).
// Тег — максимальный непрерывный участок символов класса isAlphaOrDigit
// (включая '_'), регистр сохраняется как в файле. Значение опционально:
// delim + line_value; дополнительные ведущие пробелы — часть значения
// (§2.4.1 правило 4). Дерево хранит CONC/CONT раздельно (§2.4); логическое
// значение — зона S1.1.c (LogicalValue).
func (b *treeBuilder) parseTagAndValue(rest string, number int, pl *parsedLine) {
	tagEnd := 0
	for tagEnd < len(rest) && isAlphaOrDigit(rest[tagEnd]) {
		tagEnd++
	}
	pl.tag = rest[:tagEnd]
	rest = rest[tagEnd:]
	if pl.tag == "" {
		b.missingTag(pl, number)
		// Тег пуст: остаток — значение (delim + line_value) либо пусто.
		if rest == "" {
			return
		}
		if rest[0] != ' ' {
			b.addError(diagnostics.CategorySyntax, "отсутствует разделитель после тега", number)
			pl.invalid = true
			return
		}
		pl.value = rest[1:]
		return
	}

	// Значение: опционально, delim + line_value (§2.1).
	switch {
	case rest == "":
		// Тег без значения — допустимо (§2.1: пустое значение).
	case rest[0] == ' ':
		pl.value = rest[1:]
	default:
		b.addError(diagnostics.CategorySyntax, "отсутствует разделитель перед значением", number)
		pl.invalid = true
		return
	}

	// Pointer в значении: обрамление @…@ всего значения (§2.3).
	if strings.HasPrefix(pl.value, "@") {
		b.parseValuePointer(pl, number)
	}
}

// parseHeaderXRef разбирает XREF-часть заголовка строки (после delim уровня):
// @identifier@ + delim. Возвращает остаток после XREF и признак успеха.
// Некорректный идентификатор — ошибка категории 1 и маркер, идентификатор
// сохраняется как есть (§2.6, §4.5); незавершённый XREF или нарушение
// структуры после закрывающего @ делают строку неразобранной (§2.1:
// optional_xref_ID := xref_ID + delim).
func (b *treeBuilder) parseHeaderXRef(rest string, number int, pl *parsedLine) (string, bool) {
	closeIdx := strings.Index(rest[1:], "@")
	if closeIdx < 0 {
		b.addError(diagnostics.CategorySyntax, "незавершённый XREF: нет закрывающего '@'", number)
		return "", false
	}
	closeIdx++ // Позиция закрывающего '@ (с учётом пропущенного первого символа).
	identifier := rest[1:closeIdx]
	after := rest[closeIdx+1:]
	if after != "" && after[0] != ' ' {
		b.addError(diagnostics.CategorySyntax, "после XREF отсутствует разделитель", number)
		return "", false
	}
	if after != "" {
		after = after[1:] // Разделитель поглощён.
	}
	b.setNodeXRef(pl, identifier, number, "XREF заголовка записи")
	if after == "" {
		return "", true
	}
	return after, true
}

// parseValuePointer извлекает XRef из значения-ссылки (@identifier@).
// Вызывающей стороной гарантировано: значение начинается с '@'. Значение,
// не замыкающееся на '@', pointer'ом не является (§2.3: pointer — обрамление
// @…@ всего значения): ошибка категории 1, маркер, значение сохраняется
// как есть (§2.6 — без потери данных).
func (b *treeBuilder) parseValuePointer(pl *parsedLine, number int) {
	if len(pl.value) < 2 || !strings.HasSuffix(pl.value, "@") {
		b.addError(diagnostics.CategorySyntax,
			"значение начинается с '@', но не является pointer'ом: требуется форма @identifier@ (§2.3)", number)
		pl.anomalies = append(pl.anomalies, anomalyBadXRef)
		return
	}
	identifier := pl.value[1 : len(pl.value)-1]
	b.setNodeXRef(pl, identifier, number, "pointer в значении")
}

// setNodeXRef валидирует идентификатор XREF и присваивает его узлу.
// Нормативные требования §2.3: первый символ идентификатора — alpha или
// digit (alpha включает '_'; класс согласован с bootstrap-эвристикой
// decode.go — isAlphaOrDigit); остальные символы — из множества pointer_char
// (non_at): символ '@' внутри идентификатора недопустим; длина
// идентификатора — не более maxXRefIDLen (20) символов, считанных в
// кодовых точках Unicode (§2.3: максимум 22 символа вместе с
// обрамляющими '@'). Корректный идентификатор
// сохраняется как есть (§4.5); некорректный — ошибка категории 1, маркер
// и сохранение как есть (§2.6: «XREF_ID с некорректными символами»;
// ссылка не разрешается, но данные не теряются). Разрешение — зона
// XRefIndex (S1.1.b): идентификатор, превысивший предел, валидной
// ссылкой считаться не должен.
func (b *treeBuilder) setNodeXRef(pl *parsedLine, identifier string, number int, where string) {
	switch {
	case identifier == "":
		b.addError(diagnostics.CategorySyntax, "пустой XREF_ID "+where, number)
	case !isAlphaOrDigit(identifier[0]):
		b.addError(diagnostics.CategorySyntax, "некорректный первый символ XREF_ID "+where, number)
	case strings.ContainsRune(identifier, '@'):
		b.addError(diagnostics.CategorySyntax, "XREF_ID содержит '@' "+where, number)
	case utf8.RuneCountInString(identifier) > maxXRefIDLen:
		b.addError(diagnostics.CategorySyntax,
			"превышена максимальная длина XREF_ID (максимум 20 символов, §2.3) "+where, number)
	default:
		pl.xref = identifier
		return
	}
	pl.anomalies = append(pl.anomalies, anomalyBadXRef)
	// Идентификатор сохраняется как есть (§2.6): данные не теряются.
	pl.xref = identifier
}

// missingTag фиксирует отсутствие тега при наличии уровня (§2.6): ошибка
// категории 1, узел сохраняется с пустым тегом и маркером аномалии.
func (b *treeBuilder) missingTag(pl *parsedLine, number int) {
	b.addError(diagnostics.CategorySyntax, "отсутствует тег", number)
	pl.anomalies = append(pl.anomalies, anomalyMissingTag)
}

// extractHead извлекает из HEAD-оболочки метаданные импорта (§3.5.1):
// CHAR (first-wins), ветка SOUR целиком, GEDC VERS/FORM. Прочее содержимое
// HEAD (DEST, DATE, TIME и др.) в обязательный состав B-FULL не входит
// и в дерево не сохраняется (§3.5.1).
func (b *treeBuilder) extractHead(root *buildNode) {
	for _, child := range root.children {
		switch {
		case child.n.Level == 1 && strings.EqualFold(child.n.Tag, "CHAR") && b.head.Char == "":
			b.head.Char = child.n.Value
		case child.n.Level == 1 && strings.EqualFold(child.n.Tag, "SOUR") && b.head.Sour == nil:
			b.head.Sour = child.toNode()
		case child.n.Level == 1 && strings.EqualFold(child.n.Tag, "GEDC"):
			b.extractGedc(child)
		}
	}
}

// extractGedc извлекает VERS и FORM из ветки GEDC (first-wins: productions
// допускают один GEDC {1:1}, но защита от повторного переопределения
// сохраняется).
func (b *treeBuilder) extractGedc(gedc *buildNode) {
	for _, child := range gedc.children {
		if child.n.Level != 2 {
			continue
		}
		switch {
		case strings.EqualFold(child.n.Tag, "VERS") && b.head.GedcVers == "":
			b.head.GedcVers = child.n.Value
		case strings.EqualFold(child.n.Tag, "FORM") && b.head.GedcForm == "":
			b.head.GedcForm = child.n.Value
		}
	}
}

// result собирает Document из накопленных данных: временное дерево
// конвертируется в Node-значения. XRefIndex строится в buildDocument
// после result: указатели индекса ссылаются на элементы doc.Records.
func (b *treeBuilder) result() *Document {
	doc := &Document{Head: b.head}
	if len(b.records) > 0 {
		doc.Records = make([]Node, len(b.records))
		for i, rec := range b.records {
			doc.Records[i] = *rec.toNode()
		}
	}
	if len(b.stray) > 0 {
		doc.Stray = b.stray
	}
	return doc
}

// indexXRefs строит XRefIndex документа (спецификация §4.1; DEV-007 §3.5):
// валидные XREF_ID level-0 записей; указатели — на элементы doc.Records
// (стабильны после конвертации). Дубликаты сохраняются все в исходном
// порядке; на каждое повторное вхождение выдаётся предупреждение категории 4
// (§7.2; пример 12: две записи с @I1@ — одно предупреждение). Идентификаторы
// с маркером «invalid xref» (уже ошибка категории 1, §2.6) в индекс не
// входят и ссылками не считаются.
func (b *treeBuilder) indexXRefs(doc *Document) {
	if len(doc.Records) == 0 {
		return
	}
	byID := make(map[string][]*Node, len(doc.Records))
	for i := range doc.Records {
		rec := &doc.Records[i]
		if !indexableXRef(rec.XRef, rec.Anomalies) {
			continue
		}
		if prev := byID[rec.XRef]; len(prev) > 0 {
			b.addRefWarning("дубликат XREF_ID "+rec.XRef, rec.XRef, rec.Line)
		}
		byID[rec.XRef] = append(byID[rec.XRef], rec)
	}
	doc.Index = XRefIndex{byID: byID}
}

// checkUnresolvedRefs выдаёт предупреждения категории 4 на pointer'ы
// (дочерние узлы записей) к XREF_ID вне индекса (§4.4, §7.2): значение
// сохраняется как есть, ресурс-заглушка не создаётся. Pointer на дубликат
// не неразрешён: Resolve возвращает ResolveAmbiguous, семантическая
// интерпретация неоднозначности — зона маппера (S1.2; DEV-007 §3.5).
// Заголовки записей не проверяются: их валидные XREF_ID всегда в индексе.
func (b *treeBuilder) checkUnresolvedRefs(doc *Document) {
	for i := range doc.Records {
		b.checkRefTree(&doc.Records[i], doc.Index)
	}
}

// checkRefTree обходит поддерево записи: pointer'ы проверяются в порядке
// строк исходника (дети присоединяются в порядке следования, а поддерево
// узла всегда предшествует следующему узлю того же уровня).
func (b *treeBuilder) checkRefTree(n *Node, ix XRefIndex) {
	for i := range n.Children {
		child := &n.Children[i]
		if indexableXRef(child.XRef, child.Anomalies) {
			if status, _ := ix.Resolve(child.XRef); status == ResolveNotFound {
				b.addRefWarning("неразрешённая ссылка на XREF_ID "+child.XRef+" (§4.4)", child.XRef, child.Line)
			}
		}
		b.checkRefTree(child, ix)
	}
}

// indexableXRef определяет, может ли XREF_ID войти в индекс и участвовать
// в разрешении ссылок: он непустой и без маркера «invalid xref» (§2.6, §4.1).
// Некорректный идентификатор уже имеет ошибку категории 1 и ссылкой не
// считается (§2.6 — отдельная строка таблицы: данные сохранены, но ссылка
// не разрешается).
func indexableXRef(xref string, anomalies []string) bool {
	return xref != "" && !slices.Contains(anomalies, anomalyBadXRef)
}

// toNode конвертирует узел временного дерева в Node (рекурсивно,
// с сохранением порядка и повторов детей).
func (bn *buildNode) toNode() *Node {
	out := bn.n
	if len(bn.children) > 0 {
		out.Children = make([]Node, len(bn.children))
		for i, child := range bn.children {
			out.Children[i] = *child.toNode()
		}
	}
	return &out
}

// addDiag добавляет диагностику: категория и номер строки обязательны —
// построчная диагностика всегда привязана к строке исходника (§7.2).
func (b *treeBuilder) addDiag(cat diagnostics.Category, level diagnostics.Level, msg string, line int) {
	b.diags = append(b.diags, diagnostics.Item{
		Category: cat,
		Level:    level,
		Message:  msg,
		Line:     line,
	})
}

// addError добавляет диагностику уровня error.
func (b *treeBuilder) addError(cat diagnostics.Category, msg string, line int) {
	b.addDiag(cat, diagnostics.LevelError, msg, line)
}

// addWarning добавляет диагностику уровня warning.
func (b *treeBuilder) addWarning(cat diagnostics.Category, msg string, line int) {
	b.addDiag(cat, diagnostics.LevelWarning, msg, line)
}

// addRefWarning добавляет предупреждение категории 4 (ссылки) со ссылкой
// на XREF_ID в Item.Ref (§7.2; категория 4 — зона парсера, DEV-007 §7.3).
func (b *treeBuilder) addRefWarning(msg, ref string, line int) {
	b.diags = append(b.diags, diagnostics.Item{
		Category: diagnostics.CategoryReference,
		Level:    diagnostics.LevelWarning,
		Message:  msg,
		Line:     line,
		Ref:      ref,
	})
}
