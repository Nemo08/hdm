// Package domainerrors предоставляет минимальный механизм
// представления доменных ошибок HDM.
//
// Доменные ошибки:
//   - пригодны для проверки стандартными средствами (errors.Is, errors.As);
//   - не привязаны к HTTP-кодам;
//   - не смешиваются с ошибками БД и транспортного уровня.
package domainerrors

import (
	"errors"
	"fmt"
)

// Code — класс доменной ошибки. Сопоставляется по значению.
type Code string

const (
	// CodeInvalid означает некорректные входные данные.
	CodeInvalid Code = "invalid"
	// CodeNotFound означает отсутствующий объект в доменной модели.
	CodeNotFound Code = "not_found"
	// CodeInternal означает внутреннюю ошибку предметной логики.
	CodeInternal Code = "internal"
	// CodeUnsupported означает, что конструкция корректна как Resource,
	// но её класс не поддерживается прикладным слоем: уровень поддержки
	// ниже SupportReadOnly или класс отсутствует в профиле (DEV-006 §7.3).
	// Неподдерживаемая конструкция не является некорректными входными
	// данными: для некорректных данных используется CodeInvalid.
	CodeUnsupported Code = "unsupported"
)

// Error — доменная ошибка HDM.
type Error struct {
	Code Code
	Msg  string
	Err  error // первопричина, может отсутствовать
}

// New создаёт доменную ошибку с указанными кодом и сообщением.
func New(code Code, msg string) *Error {
	return &Error{Code: code, Msg: msg}
}

// Newf создаёт доменную ошибку с форматированным сообщением.
func Newf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// Wrap оборачивает первопричину в доменную ошибку.
// Если err равен nil, возвращается nil.
func Wrap(err error, code Code, msg string) *Error {
	if err == nil {
		return nil
	}
	return &Error{Code: code, Msg: msg, Err: err}
}

// Error реализует интерфейс error.
func (e *Error) Error() string {
	if e.Err == nil {
		return e.Msg
	}
	return e.Msg + ": " + e.Err.Error()
}

// Unwrap позволяет errors.Is и errors.As проходить сквозь
// доменную ошибку к её первопричине.
func (e *Error) Unwrap() error { return e.Err }

// IsCode проверяет, имеет ли ошибка заданный доменный код
// (внешняя доменная ошибка в цепочке обёртывания).
func IsCode(err error, code Code) bool {
	var target *Error
	if errors.As(err, &target) {
		return target.Code == code
	}
	return false
}
