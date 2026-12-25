package importer_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Проверка направления зависимостей internal/importer (DEV-007 §7.1):
// разрешены internal/gedcom, internal/diagnostics и internal/domain/*
// (включая корневой пакет domain с Resolver). Импорт cmd/hdm и любых
// других внутренних зон (internal/storage, internal/app и т.п.) запрещён.
// Внешние модули в S1.2.1 контрактом не предусмотрены и не вводятся
// (AGENTS.md §5). Стандартная библиотека разрешена.

func TestImporterDependencyDirection(t *testing.T) {
	modulePath := modulePathFromGoMod(t)
	fset := token.NewFileSet()

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Собственный файл проверки исключается: его импорты (os, go/parser)
		// — средства теста, а не зависимости импортирующего кода.
		if filepath.Base(path) == "architecture_test.go" {
			return nil
		}
		file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		for _, imp := range file.Imports {
			importPath, unquoteErr := strconv.Unquote(imp.Path.Value)
			if unquoteErr != nil {
				return unquoteErr
			}
			checkDependency(t, modulePath, path, importPath)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("обход internal/importer не удался: %v", err)
	}
}

// checkDependency проверяет один импорт на соответствие DEV-007 §7.1.
func checkDependency(t *testing.T, modulePath, file, importPath string) {
	t.Helper()

	if !strings.HasPrefix(importPath, modulePath+"/") {
		first, _, _ := strings.Cut(importPath, "/")
		if strings.Contains(first, ".") {
			t.Errorf("%s: внешний модуль %q: внешние зависимости контрактом не предусмотрены", file, importPath)
		}
		return // стандартная библиотека разрешена
	}

	switch {
	case importPath == modulePath+"/internal/importer",
		importPath == modulePath+"/internal/gedcom",
		importPath == modulePath+"/internal/diagnostics",
		importPath == modulePath+"/internal/domain",
		strings.HasPrefix(importPath, modulePath+"/internal/domain/"):
		// разрешено DEV-007 §7.1; собственный пакет — импорт из внешних тестов
	default:
		t.Errorf("%s: импорт %q нарушает направление зависимостей DEV-007 §7.1 (разрешены gedcom, diagnostics, internal/domain/*)", file, importPath)
	}
}

// modulePathFromGoMod читает путь модуля из go.mod: пакет internal/importer
// лежит на два уровня ниже корня репозитория.
func modulePathFromGoMod(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("не удалось прочитать go.mod: %v", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if module, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(module)
		}
	}
	t.Fatal("путь модуля не найден в go.mod")
	return "" // недостижимо: t.Fatal завершает тест
}
