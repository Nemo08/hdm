// Package diagnostics определяет типы диагностики импорта HDM
// (DEV-007 §7.2): уровни, категории и единица диагностики.
//
// Пакет не порождает диагностику и не содержит политики отображения —
// это зона производителей (парсер internal/gedcom, маппер internal/importer)
// и отчёта (cmd/hdm).
package diagnostics

// Level — уровень диагностики (спецификация gedcom-mapping §7.2).
type Level int

const (
	// LevelError — нарушение синтаксиса/структуры, делающее строку
	// недоверенной; данные при этом сохранены.
	LevelError Level = iota
	// LevelWarning — аномалия, не блокирующая импорт, но требующая
	// внимания.
	LevelWarning
	// LevelInfo — информационное сообщение (неизвестный тег сохранён
	// и т.п.).
	LevelInfo
)

// Category — категория диагностики (спецификация gedcom-mapping §7.1).
// Категорий ровно семь.
type Category int

const (
	// CategorySyntax — 1: структура строки, уровни, разделители,
	// формат XREF.
	CategorySyntax Category = iota
	// CategoryEncoding — 2: HEAD.CHAR, декодирование, байты > 0x7F.
	CategoryEncoding
	// CategorySemantic — 3: неоднозначности проекций, противоречия,
	// аномалии кратности событий.
	CategorySemantic
	// CategoryReference — 4: неразрешённые и дублирующиеся XREF.
	CategoryReference
	// CategoryStructure — 5: пропуск уровней, строки вне записей,
	// аномалии HEAD/TRLR.
	CategoryStructure
	// CategoryData — 6: частичные/неполные значения, NCHI-
	// несоответствия, AGE-аномалии.
	CategoryData
	// CategorySupport — 7: неизвестные/пользовательские теги,
	// неподдерживаемые конструкции, отсутствие проекции.
	CategorySupport
)

// Item — единица диагностики импорта.
type Item struct {
	// Category — категория диагностики (спецификация §7.1).
	Category Category
	// Level — уровень диагностики (спецификация §7.2).
	Level Level
	// Message — человекочитаемое описание.
	Message string
	// Line — номер строки в исходнике (1-based; 0 — не привязано
	// к строке).
	Line int
	// Ref — ссылка на исходное дерево (XREF / путь), необязательна.
	Ref string
}
