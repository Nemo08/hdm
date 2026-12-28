package layer

import (
	"encoding/json"
	"fmt"
	"io"
)

// Decode разбирает слой из r, сохраняя неизвестные поля, неизвестные
// строковые значения и порядок всех массивов. При format_version выше
// поддерживаемого слой помечается ReadOnly.
func Decode(r io.Reader) (*Layer, error) {
	if r == nil {
		return nil, wrapErr(ErrInvalidFormat, "nil reader")
	}
	dec := json.NewDecoder(r)
	var l Layer
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidFormat, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, wrapErr(ErrInvalidFormat, "после слоя обнаружены дополнительные данные")
		}
		return nil, fmt.Errorf("%w: %w", ErrInvalidFormat, err)
	}
	if l.FormatVersion > SupportedFormatVersion {
		l.ReadOnly = true
	}
	return &l, nil
}

// Encode записывает слой в w без потери неизвестных полей и порядка массивов.
// Для слоёв с format_version выше поддерживаемого перезапись запрещена.
func Encode(w io.Writer, l *Layer) error {
	if w == nil {
		return wrapErr(ErrInvalidFormat, "nil writer")
	}
	if l == nil {
		return wrapErr(ErrInvalidFormat, "слой равен nil")
	}
	if l.ReadOnly || l.FormatVersion > SupportedFormatVersion {
		return wrapErr(ErrReadOnly, "перезапись запрещена")
	}
	if err := json.NewEncoder(w).Encode(l); err != nil {
		return fmt.Errorf("кодирование слоя: %w", err)
	}
	return nil
}
