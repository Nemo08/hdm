package domain

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
)

func TestNewInMemoryResolverEmpty(t *testing.T) {
	r := NewInMemoryResolver()
	if r == nil {
		t.Fatal("NewInMemoryResolver() вернула nil")
	}

	// Пустой Resolver: любой ненулевой ID даёт CodeNotFound.
	id := newTestID(t)
	_, err := r.Resolve(id)
	if !domainerrors.IsCode(err, domainerrors.CodeNotFound) {
		t.Fatalf("ожидался CodeNotFound, получено: %v", err)
	}
}

func TestInMemoryResolverAddAndResolve(t *testing.T) {
	r := NewInMemoryResolver()

	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := r.Add(&res); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := r.Resolve(res.ID())
	if err != nil {
		t.Fatalf("Resolve() вернул ошибку: %v", err)
	}
	if got != &res {
		t.Fatal("Resolve() вернул другой Resource, ожидался зарегистрированный")
	}
}

func TestInMemoryResolverPreservesIdentity(t *testing.T) {
	r := NewInMemoryResolver()

	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	if err := r.Add(&res); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	got, err := r.Resolve(res.ID())
	if err != nil {
		t.Fatalf("Resolve() вернул ошибку: %v", err)
	}
	if got.ID() != res.ID() {
		t.Fatalf("ID не сохранён: получен %v, ожидался %v", got.ID(), res.ID())
	}
}

func TestInMemoryResolverAddNilResource(t *testing.T) {
	r := NewInMemoryResolver()

	err := r.Add(nil)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для nil Resource, получено: %v", err)
	}
}

func TestInMemoryResolverAddZeroIDResource(t *testing.T) {
	r := NewInMemoryResolver()

	// Zero-value Resource не имеет валидного UUIDv7.
	var res semantic.Resource
	if !res.ID().IsZero() {
		t.Fatal("zero-value Resource должен иметь нулевой ID")
	}

	err := r.Add(&res)
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для Resource с нулевым ID, получено: %v", err)
	}
}

func TestInMemoryResolverResolveMissingID(t *testing.T) {
	r := NewInMemoryResolver()

	missing := newTestID(t)
	res, err := r.Resolve(missing)
	if res != nil {
		t.Fatal("Resolve() для отсутствующего ID должен вернуть nil Resource")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeNotFound) {
		t.Fatalf("ожидался CodeNotFound, получено: %v", err)
	}
}

func TestInMemoryResolverResolveZeroID(t *testing.T) {
	r := NewInMemoryResolver()

	res, err := r.Resolve(identity.ID{})
	if res != nil {
		t.Fatal("Resolve() для нулевого ID должен вернуть nil Resource")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("ожидался CodeInvalid для нулевого ID, получено: %v", err)
	}
}

func TestInMemoryResolverReAddReplaces(t *testing.T) {
	r := NewInMemoryResolver()

	first, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	second, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}

	if err := r.Add(&first); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if err := r.Add(&second); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}

	// Повторная регистрация того же ID заменяет ресурс.
	replaced := first // копия структуры с тем же ID
	if err := r.Add(&replaced); err != nil {
		t.Fatalf("повторный Add() вернул ошибку: %v", err)
	}

	got, err := r.Resolve(first.ID())
	if err != nil {
		t.Fatalf("Resolve() вернул ошибку: %v", err)
	}
	if got != &replaced {
		t.Fatal("повторная регистрация не заменила ранее зарегистрированный Resource")
	}

	// Другой ID не затронут заменой.
	gotSecond, err := r.Resolve(second.ID())
	if err != nil || gotSecond != &second {
		t.Fatalf("второй ресурс разрешён неверно: %v, %v", gotSecond, err)
	}
}

// Resolver не создаёт и не изменяет ID ресурсов.
func TestInMemoryResolverDoesNotCreateIDs(t *testing.T) {
	r := NewInMemoryResolver()

	res, err := semantic.New()
	if err != nil {
		t.Fatalf("semantic.New() вернул ошибку: %v", err)
	}
	originalID := res.ID()

	if err := r.Add(&res); err != nil {
		t.Fatalf("Add() вернул ошибку: %v", err)
	}
	if res.ID() != originalID {
		t.Fatal("Add() изменил ID ресурса")
	}

	got, err := r.Resolve(originalID)
	if err != nil {
		t.Fatalf("Resolve() вернул ошибку: %v", err)
	}
	if got.ID() != originalID {
		t.Fatal("Resolve() вернул ресурс с изменённым ID")
	}
}

// InMemoryResolver должен реализовать интерфейс Resolver.
var _ Resolver = (*InMemoryResolver)(nil)
