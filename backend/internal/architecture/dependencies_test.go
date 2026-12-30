package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Inspect source imports instead of runtime behavior so violations fail before wiring a server.
func TestLayerDependencies(t *testing.T) {
	forbidden := map[string]map[string]bool{
		"api":       {"cluster": true, "poller": true, "scheduler": true, "simulator": true},
		"store":     {"api": true, "service": true, "cluster": true, "poller": true, "scheduler": true, "simulator": true},
		"poller":    {"api": true, "cluster": true},
		"simulator": {"api": true, "cluster": true},
		"scheduler": {"api": true, "cluster": true},
		"cluster":   {"api": true, "poller": true, "scheduler": true, "simulator": true},
	}
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel("..", path)
		if err != nil {
			return err
		}
		layer := strings.Split(filepath.ToSlash(rel), "/")[0]
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == "api/governance_workflow_handlers.go" || filepath.ToSlash(rel) == "api/governance_handlers.go" || filepath.ToSlash(rel) == "api/governance_incident_handlers.go" || filepath.ToSlash(rel) == "api/governance_adapter_handlers.go" || filepath.ToSlash(rel) == "api/governance_report_handlers.go" || filepath.ToSlash(rel) == "api/evidence_bundle_handlers.go" || filepath.ToSlash(rel) == "api/attachment_handlers.go" || filepath.ToSlash(rel) == "api/inspection_plan_handlers.go" || filepath.ToSlash(rel) == "api/governance_operations_handlers.go" {
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				receiver, ok := selector.X.(*ast.Ident)
				if ok && receiver.Name == "s" && (selector.Sel.Name == "pg" || selector.Sel.Name == "autoSyncWikiAsync") {
					t.Errorf("%s: workflow handlers must call services instead of %s", rel, selector.Sel.Name)
				}
				return true
			})
		}
		for _, imp := range file.Imports {
			target, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(target, "dcim/internal/") {
				continue
			}
			dependency := strings.Split(strings.TrimPrefix(target, "dcim/internal/"), "/")[0]
			blocked := forbidden[layer][dependency]
			if (filepath.ToSlash(rel) == "api/governance_workflow_handlers.go" || filepath.ToSlash(rel) == "api/governance_handlers.go" || filepath.ToSlash(rel) == "api/governance_incident_handlers.go" || filepath.ToSlash(rel) == "api/governance_adapter_handlers.go" || filepath.ToSlash(rel) == "api/governance_report_handlers.go" || filepath.ToSlash(rel) == "api/evidence_bundle_handlers.go" || filepath.ToSlash(rel) == "api/attachment_handlers.go" || filepath.ToSlash(rel) == "api/inspection_plan_handlers.go" || filepath.ToSlash(rel) == "api/governance_operations_handlers.go") && dependency == "store" {
				blocked = true
			}
			if layer == "domain" || layer == "obs" {
				blocked = true
			}
			if layer == "service" || layer == "profile" || layer == "report" || layer == "filestore" {
				blocked = dependency != "domain"
			}
			if blocked {
				t.Errorf("%s: forbidden dependency %s -> %s", rel, layer, dependency)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
