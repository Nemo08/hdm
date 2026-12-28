// Package gedcom реализует минимальный безпотерьный импортер базового
// подмножества GEDCOM 5.5.1 / 7.0 в автономный слой LAYER v1.
package gedcom

import (
	"bufio"
	"io"
	"strconv"
	"strings"
)

// Line — одна строка входного GEDCOM-файла.
type Line struct {
	Index int
	Level int
	Xref  string
	Tag   string
	Value string
	Raw   string
	Valid bool
}

// Record — строка GEDCOM с дочерними записями в порядке файла.
type Record struct {
	Line
	Children []*Record
}

// Child возвращает первого прямого потомка с заданным тегом.
func (r *Record) Child(tag string) *Record {
	for _, c := range r.Children {
		if strings.EqualFold(c.Tag, tag) {
			return c
		}
	}
	return nil
}

// ChildrenByTag возвращает всех прямых потомков с заданным тегом.
func (r *Record) ChildrenByTag(tag string) []*Record {
	var out []*Record
	for _, c := range r.Children {
		if strings.EqualFold(c.Tag, tag) {
			out = append(out, c)
		}
	}
	return out
}

// Text склеивает значение записи с дочерними CONT (перевод строки) и CONC.
func (r *Record) Text() string {
	var b strings.Builder
	b.WriteString(r.Value)
	for _, c := range r.Children {
		switch {
		case strings.EqualFold(c.Tag, "CONT"):
			b.WriteByte('\n')
			b.WriteString(c.Value)
		case strings.EqualFold(c.Tag, "CONC"):
			b.WriteString(c.Value)
		}
	}
	return b.String()
}

// Parse потоково разбирает строки GEDCOM и возвращает дерево записей
// верхнего уровня и все строки в исходном порядке. Некорректные строки
// не прерывают разбор: они остаются в lines с Valid == false.
func Parse(r io.Reader) ([]*Record, []Line, error) {
	if r == nil {
		return nil, nil, io.ErrUnexpectedEOF
	}
	reader := bufio.NewReader(r)
	var lines []Line
	var roots []*Record
	var stack []*Record
	for index := 0; ; index++ {
		raw, err := reader.ReadString('\n')
		if len(raw) > 0 {
			line := parseLine(index, strings.TrimRight(raw, "\r\n"))
			lines = append(lines, line)
			if line.Valid {
				rec := &Record{Line: line}
				attach(&roots, &stack, rec)
			}
		}
		if err == io.EOF {
			return roots, lines, nil
		}
		if err != nil {
			return nil, nil, err
		}
	}
}

func attach(roots *[]*Record, stack *[]*Record, rec *Record) {
	if rec.Level == 0 {
		*roots = append(*roots, rec)
		*stack = []*Record{rec}
		return
	}
	cut := rec.Level - 1
	if cut >= len(*stack) {
		return
	}
	*stack = (*stack)[:cut+1]
	parent := (*stack)[cut]
	parent.Children = append(parent.Children, rec)
	*stack = append(*stack, rec)
}

func parseLine(index int, raw string) Line {
	line := Line{Index: index, Raw: raw}
	content := strings.TrimPrefix(raw, "\ufeff")
	parts := strings.SplitN(content, " ", 2)
	level, err := strconv.Atoi(parts[0])
	if err != nil || level < 0 {
		return line
	}
	line.Level = level
	if len(parts) < 2 {
		return line
	}
	rest := strings.TrimLeft(parts[1], " \t")
	tok, tail := splitToken(rest)
	if tok == "" {
		return line
	}
	if level == 0 && strings.HasPrefix(tok, "@") && strings.HasSuffix(tok, "@") && len(tok) > 2 {
		line.Xref = tok
		tok, tail = splitToken(tail)
		if tok == "" {
			return line
		}
	}
	line.Tag = strings.ToUpper(tok)
	line.Value = strings.TrimRight(tail, " \t")
	line.Valid = true
	return line
}

func splitToken(s string) (string, string) {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], strings.TrimLeft(s[i+1:], " \t")
	}
	return s, ""
}

// claimTree помечает все строки поддерева как принадлежащие bucket.
func claimTree(rec *Record, bucket *rawBucket, claims map[int]*rawBucket) {
	claims[rec.Index] = bucket
	for _, c := range rec.Children {
		claimTree(c, bucket, claims)
	}
}
