package config

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

type sourceFile struct {
	path string
	data []byte
}
type sourceEdit struct {
	start, end int
	text       string
}
type moduleScope []string

func (s moduleScope) name(kind, name string) string {
	return "__crico_m_" + hex.EncodeToString([]byte(strings.Join(s, "\x00"))) + "_" + kind + "_" + name
}
func (s moduleScope) child(name string) moduleScope {
	return append(append(moduleScope(nil), s...), name)
}

// rewriteExpr rewrites only absolute traversals, preserving all other HCL
// syntax and lexical scopes. Module outputs and inputs become scoped locals.
func rewriteExpr(src []byte, e hcl.Expression, scope moduleScope) (string, error) {
	r := e.Range()
	edits := []sourceEdit{}
	for _, tr := range e.Variables() {
		var replacement string
		count := 0
		switch tr.RootName() {
		case "resource", "data":
			if len(scope) == 0 || len(tr) < 3 {
				continue
			}
			typ, ok := tr[1].(hcl.TraverseAttr)
			name, ok2 := tr[2].(hcl.TraverseAttr)
			if !ok || !ok2 {
				return "", fmt.Errorf("invalid module resource reference")
			}
			replacement, count = tr.RootName()+"."+typ.Name+"."+scope.name("r", name.Name), 3
		case "local", "var":
			if len(scope) == 0 || len(tr) < 2 {
				continue
			}
			name, ok := tr[1].(hcl.TraverseAttr)
			if !ok {
				return "", fmt.Errorf("invalid module reference")
			}
			kind := "l"
			if tr.RootName() == "var" {
				kind = "v"
			}
			replacement, count = "local."+scope.name(kind, name.Name), 2
		case "module":
			if len(tr) < 3 {
				return "", fmt.Errorf("module reference requires an output")
			}
			name, ok := tr[1].(hcl.TraverseAttr)
			output, ok2 := tr[2].(hcl.TraverseAttr)
			if !ok || !ok2 {
				return "", fmt.Errorf("invalid module output")
			}
			replacement, count = "local."+scope.child(name.Name).name("o", output.Name), 3
		}
		if count > 0 {
			span := tr[:count].SourceRange()
			edits = append(edits, sourceEdit{span.Start.Byte, span.End.Byte, replacement})
		}
	}
	return editSource(src, r.Start.Byte, r.End.Byte, edits)
}
func editSource(src []byte, start, end int, edits []sourceEdit) (string, error) {
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	last := end
	out := string(src[start:end])
	for _, e := range edits {
		if e.start < start || e.end > last || e.end < e.start {
			return "", fmt.Errorf("overlapping module edits")
		}
		out = out[:e.start-start] + e.text + out[e.end-start:]
		last = e.start
	}
	return out, nil
}

func expandModules(root string, allowed []string) ([]sourceFile, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	permitted := map[string]bool{}
	for _, path := range allowed {
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return nil, fmt.Errorf("invalid module directory")
		}
		permitted[path] = true
	}
	var files []sourceFile
	var locals strings.Builder
	stack := map[string]bool{}
	var visit func(string, moduleScope, map[string]string) error
	visit = func(dir string, scope moduleScope, inputs map[string]string) error {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return fmt.Errorf("module directory unavailable")
		}
		if len(scope) > 0 && !permitted[real] {
			return fmt.Errorf("module directory is not explicitly connected")
		}
		if stack[real] {
			return fmt.Errorf("module cycle")
		}
		if len(scope) > 32 {
			return fmt.Errorf("module nesting limit exceeded")
		}
		stack[real] = true
		defer delete(stack, real)
		entries, err := os.ReadDir(real)
		if err != nil {
			return err
		}
		declaredVars, modules := map[string]bool{}, map[string]bool{}
		type child struct {
			dir    string
			scope  moduleScope
			inputs map[string]string
		}
		var children []child
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".hcl") {
				continue
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("HCL symlink")
			}
			path := filepath.Join(real, entry.Name())
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			f, d := hclsyntax.ParseConfig(src, path, hcl.Pos{Line: 1, Column: 1})
			if d.HasErrors() {
				return fmt.Errorf("invalid HCL: %s", path)
			}
			body := f.Body.(*hclsyntax.Body)
			edits := []sourceEdit{}
			addRange := func(r hcl.Range, text string) { edits = append(edits, sourceEdit{r.Start.Byte, r.End.Byte, text}) }
			var walk func(*hclsyntax.Block) error
			walk = func(b *hclsyntax.Block) error {
				for _, a := range b.Body.Attributes {
					v, err := rewriteExpr(src, a.Expr, scope)
					if err != nil {
						return err
					}
					addRange(a.Expr.Range(), v)
				}
				for _, nested := range b.Body.Blocks {
					if err := walk(nested); err != nil {
						return err
					}
				}
				return nil
			}
			for _, b := range body.Blocks {
				if len(b.Labels) > 0 && strings.HasPrefix(b.Labels[len(b.Labels)-1], "__crico_") {
					return fmt.Errorf("reserved module name")
				}
				switch b.Type {
				case "module":
					if len(b.Labels) != 1 || modules[b.Labels[0]] || len(b.Body.Blocks) > 0 {
						return fmt.Errorf("invalid module")
					}
					name := b.Labels[0]
					modules[name] = true
					a := b.Body.Attributes["source"]
					if a == nil {
						return fmt.Errorf("module source required")
					}
					source, err := stringValue(a.Expr)
					if err != nil || !(strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") || filepath.IsAbs(source)) {
						return fmt.Errorf("only explicitly connected local modules are supported")
					}
					if !filepath.IsAbs(source) {
						source = filepath.Join(real, source)
					}
					args := map[string]string{}
					for key, attr := range b.Body.Attributes {
						if key == "source" {
							continue
						}
						v, err := rewriteExpr(src, attr.Expr, scope)
						if err != nil {
							return err
						}
						args[key] = v
					}
					children = append(children, child{source, scope.child(name), args})
					addRange(b.Range(), "")
				case "variable":
					if len(scope) == 0 {
						if err := walk(b); err != nil {
							return err
						}
						continue
					}
					if len(b.Labels) != 1 || declaredVars[b.Labels[0]] || len(b.Body.Blocks) > 0 {
						return fmt.Errorf("invalid module variable")
					}
					name := b.Labels[0]
					declaredVars[name] = true
					for key := range b.Body.Attributes {
						if key != "default" {
							return fmt.Errorf("invalid module variable attribute")
						}
					}
					value, ok := inputs[name]
					if !ok {
						a := b.Body.Attributes["default"]
						if a == nil {
							return fmt.Errorf("missing module input %s", name)
						}
						v, err := constant(a.Expr)
						if err != nil {
							return err
						}
						value = string(hclwrite.TokensForValue(v).Bytes())
					}
					fmt.Fprintf(&locals, "  %s = %s\n", scope.name("v", name), value)
					addRange(b.Range(), "")
				case "output":
					if len(scope) == 0 || len(b.Labels) != 1 || len(b.Body.Attributes) != 1 || len(b.Body.Blocks) > 0 || b.Body.Attributes["value"] == nil {
						return fmt.Errorf("invalid module output")
					}
					value, err := rewriteExpr(src, b.Body.Attributes["value"].Expr, scope)
					if err != nil {
						return err
					}
					fmt.Fprintf(&locals, "  %s = %s\n", scope.name("o", b.Labels[0]), value)
					addRange(b.Range(), "")
				default:
					if len(scope) > 0 && (b.Type == "project" || b.Type == "service" || b.Type == "policy") {
						return fmt.Errorf("module cannot declare %s", b.Type)
					}
					if len(scope) > 0 && (b.Type == "resource" || b.Type == "action" || b.Type == "data") && len(b.Labels) == 2 {
						addRange(b.LabelRanges[1], string(hclwrite.TokensForValue(cty.StringVal(scope.name("r", b.Labels[1]))).Bytes()))
					}
					if b.Type == "locals" {
						for name, a := range b.Body.Attributes {
							if strings.HasPrefix(name, "__crico_") {
								return fmt.Errorf("reserved local name")
							}
							if len(scope) > 0 {
								addRange(a.NameRange, scope.name("l", name))
							}
						}
					}
					if err := walk(b); err != nil {
						return err
					}
				}
			}
			text, err := editSource(src, 0, len(src), edits)
			if err != nil {
				return err
			}
			files = append(files, sourceFile{path, []byte(text)})
		}
		for name := range inputs {
			if !declaredVars[name] {
				return fmt.Errorf("unknown module input %s", name)
			}
		}
		for _, c := range children {
			if err := visit(c.dir, c.scope, c.inputs); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root, nil, nil); err != nil {
		return nil, err
	}
	if locals.Len() > 0 {
		files = append(files, sourceFile{"__crico_modules.hcl", []byte("locals {\n" + locals.String() + "}\n")})
	}
	return files, nil
}
