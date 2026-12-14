package polar_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCoreStaysFrameworkFree ensures the root polar package depends only on the
// Go standard library and github.com/bowerbird-si/laravel-go-webhooks (never
// go.laravel.com), keeping it lightweight and 32-bit clean.
func TestCoreStaysFrameworkFree(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("ParseFile(%s): %v", name, err)
		}
		for _, imp := range file.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(path, ".") && path != "github.com/bowerbird-si/laravel-go-webhooks" {
				t.Errorf("%s imports unexpected external package %q", name, path)
			}
		}
	}
}
