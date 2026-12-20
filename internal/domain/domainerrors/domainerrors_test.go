package domainerrors_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
)

var errSentinel = errors.New("сентинел-первопричина")

func TestNewAndIsCode(t *testing.T) {
	err := domainerrors.New(domainerrors.CodeInvalid, "некорректный ввод")
	if err.Error() != "некорректный ввод" {
		t.Fatalf("неожиданное сообщение ошибки: %q", err.Error())
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatal("IsCode не распознал код ошибки")
	}
	if domainerrors.IsCode(err, domainerrors.CodeInternal) {
		t.Fatal("IsCode сработал для несовпадающего кода")
	}
	if !errors.Is(err, err) {
		t.Fatal("errors.Is не сработал для доменной ошибки")
	}
}

func TestNewfFormatsMessage(t *testing.T) {
	err := domainerrors.Newf(domainerrors.CodeInvalid, "поле %q: значение %d", "name", 42)
	if err.Error() != `поле "name": значение 42` {
		t.Fatalf("неожиданное форматированное сообщение: %q", err.Error())
	}
}

func TestWrapPassesCauseThrough(t *testing.T) {
	wrapped := domainerrors.Wrap(errSentinel, domainerrors.CodeInternal, "генерация")
	if !errors.Is(wrapped, errSentinel) {
		t.Fatal("errors.Is не пробился к первопричине через доменную ошибку")
	}
	if wrapped.Error() != "генерация: сентинел-первопричина" {
		t.Fatalf("неожиданное сообщение обёрнутой ошибки: %q", wrapped.Error())
	}
	if !domainerrors.IsCode(wrapped, domainerrors.CodeInternal) {
		t.Fatal("IsCode не распознал код обёрнутой ошибки")
	}
}

func TestWrapNilReturnsNil(t *testing.T) {
	if err := domainerrors.Wrap(nil, domainerrors.CodeInternal, "не должно случиться"); err != nil {
		t.Fatalf("Wrap(nil, ...) верил ошибку вместо nil: %v", err)
	}
}

func TestAsExtractsDomainError(t *testing.T) {
	inner := domainerrors.New(domainerrors.CodeInvalid, "внутренняя")
	outer := fmt.Errorf("контекст вызова: %w", inner)

	var target *domainerrors.Error
	if !errors.As(outer, &target) {
		t.Fatal("errors.As не извлёк доменную ошибку из цепочки")
	}
	if target.Code != domainerrors.CodeInvalid {
		t.Fatalf("неожиданный код извлечённой ошибки: %q", target.Code)
	}
	if target.Err != nil {
		t.Fatalf("у извлечённой ошибки не должно быть первопричины: %v", target.Err)
	}
}

func TestIsCodeOnForeignError(t *testing.T) {
	if domainerrors.IsCode(errSentinel, domainerrors.CodeInvalid) {
		t.Fatal("IsCode сработал для чужой ошибки")
	}
	if domainerrors.IsCode(nil, domainerrors.CodeInvalid) {
		t.Fatal("IsCode сработал для nil")
	}
}
