package layer_test

import (
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/layer"
)

func TestNewCreatesLayer(t *testing.T) {
	l, err := layer.New("Древний Рим")
	if err != nil {
		t.Fatalf("New() вернул неожиданную ошибку: %v", err)
	}
	if l.ID().IsZero() {
		t.Fatal("New() создал Layer с нулевым ID")
	}
	if l.Name() != "Древний Рим" {
		t.Fatalf("неожиданное имя Layer: %q", l.Name())
	}
}

func TestNewWithEmptyName(t *testing.T) {
	_, err := layer.New("")
	if err == nil {
		t.Fatal("New() приняла пустое имя")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Fatalf("New() вернула ошибку без кода %q: %v", domainerrors.CodeInvalid, err)
	}
}

func TestNewWithWhitespaceOnlyName(t *testing.T) {
	for _, name := range []string{" ", "\t", "\n", "   \t \n  "} {
		_, err := layer.New(name)
		if err == nil {
			t.Fatalf("New() приняла имя только из пробелов: %q", name)
		}
		if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
			t.Fatalf("New(%q) вернула ошибку без кода %q: %v", name, domainerrors.CodeInvalid, err)
		}
	}
}

func TestNewTrimsNameEdges(t *testing.T) {
	l, err := layer.New("  Древний Рим  ")
	if err != nil {
		t.Fatalf("New() вернула неожиданную ошибку: %v", err)
	}
	if l.Name() != "Древний Рим" {
		t.Fatalf("пробелы по краям не обрезаны: %q", l.Name())
	}
}

func TestNewSupportsUnicodeNames(t *testing.T) {
	names := []string{
		"Древний Рим",
		"魏書·食貨志",
		"Émile Zola",
		"🏛️ Античность",
	}
	for _, name := range names {
		l, err := layer.New(name)
		if err != nil {
			t.Fatalf("New(%q) вернула неожиданную ошибку: %v", name, err)
		}
		if l.Name() != name {
			t.Fatalf("Unicode-имя исказилось: %q != %q", l.Name(), name)
		}
	}
}

func TestRenameChangesName(t *testing.T) {
	l, err := layer.New("старое имя")
	if err != nil {
		t.Fatalf("New() вернула неожиданную ошибку: %v", err)
	}
	if err := l.Rename("  новое имя  "); err != nil {
		t.Fatalf("Rename() вернула неожиданную ошибку: %v", err)
	}
	if l.Name() != "новое имя" {
		t.Fatalf("неожиданное имя после переименования: %q", l.Name())
	}
}

func TestRenameRejectsInvalidName(t *testing.T) {
	l, err := layer.New("исходное имя")
	if err != nil {
		t.Fatalf("New() вернула неожиданную ошибку: %v", err)
	}
	originalName := l.Name()

	for _, name := range []string{"", "   "} {
		if err := l.Rename(name); err == nil {
			t.Fatalf("Rename(%q) не вернула ошибку", name)
		} else if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
			t.Fatalf("Rename(%q) вернула ошибку без кода %q: %v", name, domainerrors.CodeInvalid, err)
		}
		if l.Name() != originalName {
			t.Fatalf("неудачное переименование изменило имя: %q != %q", l.Name(), originalName)
		}
	}
}

func TestRenamePreservesID(t *testing.T) {
	l, err := layer.New("исходное имя")
	if err != nil {
		t.Fatalf("New() вернула неожиданную ошибку: %v", err)
	}
	idBefore := l.ID()

	if err := l.Rename("новое имя"); err != nil {
		t.Fatalf("Rename() вернула неожиданную ошибку: %v", err)
	}
	if l.ID() != idBefore {
		t.Fatalf("ID изменился после переименования: %s != %s", l.ID(), idBefore)
	}
}

func TestIndependentlyCreatedLayersHaveDistinctIDs(t *testing.T) {
	first, err := layer.New("первый")
	if err != nil {
		t.Fatalf("New() вернула неожиданную ошибку: %v", err)
	}
	second, err := layer.New("второй")
	if err != nil {
		t.Fatalf("New() вернула неожиданную ошибку: %v", err)
	}
	if first.ID() == second.ID() {
		t.Fatalf("независимо созданные Layer получили одинаковый ID: %s", first.ID())
	}
}
