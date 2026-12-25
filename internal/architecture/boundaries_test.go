package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDependencyBoundaries(t *testing.T) {
	const module = "ce-transactions/internal/"
	for _, layer := range []struct {
		name    string
		dir     string
		allowed []string
	}{
		{"financial domain", "domain/financial", nil},
		{"financial application", "application/financial", []string{module + "domain/financial"}},
		{"financial HTTP adapter", "adapter/inbound/financialhttp", []string{
			module + "application/financial", module + "domain/financial", "github.com/gofiber/fiber/v2",
		}},
		{"access domain", "domain/access", nil},
		{"access application", "application/access", []string{module + "domain/access"}},
		{"access HTTP adapter", "adapter/inbound/accesshttp", []string{
			module + "application/access", module + "domain/access", "github.com/gofiber/fiber/v2",
		}},
	} {
		t.Run(layer.name, func(t *testing.T) {
			visited := 0
			err := filepath.WalkDir(filepath.Join("..", layer.dir), func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
					return nil
				}
				file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
				if err != nil {
					return err
				}
				visited++
				for _, ref := range file.Imports {
					dep, err := strconv.Unquote(ref.Path.Value)
					if err != nil {
						return err
					}
					if dep == "database/sql" || strings.HasPrefix(dep, "database/sql/") || dep == "net/http" || strings.HasPrefix(dep, "net/http/") || dep == "C" {
						t.Errorf("%s imports %s", path, dep)
						continue
					}
					first, _, _ := strings.Cut(dep, "/")
					if first != "ce-transactions" && !strings.Contains(first, ".") {
						continue
					}
					allowed := false
					for _, prefix := range layer.allowed {
						if dep == prefix || strings.HasPrefix(dep, prefix+"/") {
							allowed = true
							break
						}
					}
					if !allowed {
						t.Errorf("%s imports %s", path, dep)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if visited == 0 {
				t.Fatal("no production Go files checked")
			}
		})
	}
}
