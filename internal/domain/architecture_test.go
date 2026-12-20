package domain_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// allowedExternal — внешние модули, зависимость от которых
// разрешена в Domain Core на текущем этапе.
var allowedExternal = []string{
	"github.com/gofrs/uuid/v5",
}

// forbiddenStdlib — пакеты стандартной библиотеки, указывающие
// на зависимость Domain Core от инфраструктуры:
// файловой системы, сети, баз данных, системных вызовов.
var forbiddenStdlib = []string{
	"os",
	"io/fs",
	"net",
	"database",
	"syscall",
}

// TestDomainCoreDoesNotDependOnInfrastructure проверяет требование
// DEV-001 §3.2: Domain Core не зависит от инфраструктуры.
//
// Проверка выполняется по импортам всех файлов internal/domain:
// импорты внутри собственного модуля разрешены, внешний модуль
// должен присутствовать в allow-списке, запрещённые пакеты
// стандартной библиотеки — отсутствовать.
func TestDomainCoreDoesNotDependOnInfrastructure(t *testing.T) {
	modulePath := findModulePath(t)
	fset := token.NewFileSet()

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Собственный файл проверки исключается: он использует средства
		// работы с файловой системой и go/parser, и эти импорты не являются
		// зависимостью доменного кода.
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
			checkImport(t, modulePath, path, importPath)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("обход internal/domain не удался: %v", err)
	}
}

// findModulePath поднимается от internal/domain к корню репозитория
// и читает путь модуля из go.mod.
func findModulePath(t *testing.T) string {
	t.Helper()

	dir := "."
	for range 8 { // internal/domain лежит на два уровня ниже корня; 8 — с запасом
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			for line := range strings.SplitSeq(string(data), "\n") {
				if module, ok := strings.CutPrefix(line, "module "); ok {
					return strings.TrimSpace(module)
				}
			}
		}
		dir = filepath.Join(dir, "..")
	}
	t.Fatal("go.mod не найден выше internal/domain")
	return "" // недостижимо: t.Fatal завершает тест
}

func checkImport(t *testing.T, modulePath, file, importPath string) {
	t.Helper()

	if importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/") {
		return // импорты внутри собственного модуля
	}

	firstSegment, _, _ := strings.Cut(importPath, "/")
	if strings.Contains(firstSegment, ".") {
		// Внешний модуль: разрешены только из allow-списка.
		if !slices.Contains(allowedExternal, importPath) {
			t.Errorf("%s: внешний импорт %q не разрешён для Domain Core", file, importPath)
		}
		return
	}
	for _, forbidden := range forbiddenStdlib {
		if importPath == forbidden || strings.HasPrefix(importPath, forbidden+"/") {
			t.Errorf("%s: импорт %q указывает на зависимость от инфраструктуры", file, importPath)
		}
	}
}
