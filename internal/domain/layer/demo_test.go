package layer_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/Nemo08/hdm/internal/domain/layer"
)

func TestDemoLayerFileValidates(t *testing.T) {
	data, err := os.ReadFile("../../../frontend/demo-layer.json")
	if err != nil {
		t.Fatalf("чтение демо-файла: %v", err)
	}
	l, err := layer.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode демо-файла: %v", err)
	}
	res := l.Validate()
	if res.State == layer.ValidationInvalid {
		t.Fatalf("демо-файл Invalid: errors=%v warnings=%v", res.Errors, res.Warnings)
	}
	for _, w := range res.Warnings {
		t.Logf("warning: %v", w)
	}
}
