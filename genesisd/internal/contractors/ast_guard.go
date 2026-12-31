package contractors

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

// forbiddenLawImports blocks OS, process-execution, raw network, filesystem, and memory-escape
// packages inside citizen-authored `laws/*.go` patches before `go test` ever compiles them.
var forbiddenLawImports = map[string]bool{
	"os":            true,
	"os/exec":       true,
	"os/signal":     true,
	"os/user":       true,
	"syscall":       true,
	"unsafe":        true,
	"plugin":        true,
	"runtime/cgo":   true,
	"io/ioutil":     true,
	"net":           true,
	"net/url":       true,
	"net/rpc":       true,
	"net/smtp":      true,
	"path/filepath": true,
	"C":             true,
}

// forbiddenHTTPSelectors prevents `laws/*.go` HTTP route handlers from making outbound client calls.
var forbiddenHTTPSelectors = map[string]bool{
	"Get":                   true,
	"Post":                  true,
	"PostForm":              true,
	"Head":                  true,
	"Client":                true,
	"DefaultClient":         true,
	"Transport":             true,
	"DefaultTransport":      true,
	"NewRequest":            true,
	"NewRequestWithContext": true,
}

// validateLawsASTSafe walks every `.go` file under `<wtDir>/laws` using Go's AST parser and rejects
// forbidden system/network imports or outbound HTTP client usage BEFORE `go test` compiles or runs any code.
func validateLawsASTSafe(wtDir string) error {
	lawsDir := filepath.Join(wtDir, "laws")
	fset := token.NewFileSet()
	var violations []string

	err := filepath.WalkDir(lawsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if strings.Contains(err.Error(), "no such file") {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(wtDir, path)
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			violations = append(violations, fmt.Sprintf("%s: parse error: %v", rel, perr))
			return nil
		}
		httpAliases := map[string]bool{}
		for _, imp := range f.Imports {
			pkgPath, uerr := strconv.Unquote(imp.Path.Value)
			if uerr != nil {
				continue
			}
			if forbiddenLawImports[pkgPath] {
				violations = append(violations, fmt.Sprintf("%s: forbidden import %q", rel, pkgPath))
			}
			if pkgPath == "net/http" {
				alias := "http"
				if imp.Name != nil && imp.Name.Name != "" && imp.Name.Name != "_" {
					alias = imp.Name.Name
				}
				httpAliases[alias] = true
			}
		}
		if len(httpAliases) > 0 {
			ast.Inspect(f, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && httpAliases[id.Name] && forbiddenHTTPSelectors[sel.Sel.Name] {
					violations = append(violations, fmt.Sprintf("%s: forbidden outbound http.%s call", rel, sel.Sel.Name))
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(violations) > 0 {
		return fmt.Errorf("security AST policy violation in laws/: %s", strings.Join(violations, "; "))
	}
	return nil
}
