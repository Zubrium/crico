package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var projectName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// Init creates missing project files and preserves existing configuration.
func (e Engine) Init(ctx context.Context, name string) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if name == "" {
		absolute, err := filepath.Abs(e.Dir)
		if err != nil {
			return Report{}, err
		}
		name = filepath.Base(absolute)
	}
	if !projectName.MatchString(name) {
		return Report{}, fmt.Errorf("invalid project name")
	}
	if err := os.MkdirAll(e.Dir, 0755); err != nil {
		return Report{}, err
	}
	entries, err := os.ReadDir(e.Dir)
	if err != nil {
		return Report{}, err
	}
	var skipped []string
	hasHCL := false
	for _, f := range entries {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".hcl") {
			hasHCL = true
		}
	}
	create := func(path, content string) error {
		f, err := os.OpenFile(filepath.Join(e.Dir, path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(err) {
			skipped = append(skipped, path)
			return nil
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(content)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	if hasHCL {
		skipped = append(skipped, "main.hcl")
	} else {
		if err = create("main.hcl", fmt.Sprintf("project %q {}\n", name)); err != nil {
			return Report{}, err
		}
	}
	if err = create("crico.yaml", "services: {}\n# HTTPS credentials must be bound to the recipient and address.\n# token_env: CRICO_TOKEN\n"); err != nil {
		return Report{}, err
	}
	path := filepath.Join(e.Dir, ".gitignore")
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return Report{}, err
	}
	present := false
	for _, line := range strings.Split(string(old), "\n") {
		if strings.TrimSpace(line) == ".crico/" || strings.TrimSpace(line) == ".crico" {
			present = true
		}
	}
	if !present {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		if err != nil {
			return Report{}, err
		}
		prefix := ""
		if len(old) > 0 && old[len(old)-1] != '\n' {
			prefix = "\n"
		}
		_, err = f.WriteString(prefix + ".crico/\n")
		ce := f.Close()
		if err != nil {
			return Report{}, err
		}
		if ce != nil {
			return Report{}, ce
		}
	}
	c, err := e.load()
	if err != nil {
		return Report{Project: name}, err
	}
	return Report{Project: c.Project, SkippedTemplates: skipped}, nil
}

// GenerateReference writes a deterministic reference from the live discovery
// snapshot. Output must be a relative directory inside the project.
func (e Engine) GenerateReference(ctx context.Context, dir string) (Report, error) {
	_, r, err := e.discover(ctx)
	if err != nil {
		return r, err
	}
	if dir == "" {
		dir = "docs/reference/generated"
	}
	clean := filepath.Clean(dir)
	if filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return r, fmt.Errorf("reference path must be inside project")
	}
	root, err := filepath.Abs(e.Dir)
	if err != nil {
		return r, err
	}
	target := filepath.Join(root, clean)
	// Reject existing symlink components before writing.
	for p := target; p != root; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return r, fmt.Errorf("reference path contains a symlink")
		}
		if err != nil && !os.IsNotExist(err) {
			return r, err
		}
	}
	if err = os.MkdirAll(target, 0755); err != nil {
		return r, err
	}
	names := make([]string, 0, len(r.Schemas))
	for n := range r.Schemas {
		names = append(names, n)
	}
	sort.Strings(names)
	var md strings.Builder
	md.WriteString("# Справочник Crico\n\n")
	escape := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "`", "&#96;") }
	for _, name := range names {
		s := r.Schemas[name]
		fmt.Fprintf(&md, "## %s\n\nСхема %s\n\n", escape(name), escape(s.Version))
		types := make([]string, 0, len(s.Resources))
		for typ := range s.Resources {
			types = append(types, typ)
		}
		sort.Strings(types)
		for _, typ := range types {
			res := s.Resources[typ]
			fmt.Fprintf(&md, "### %s\n\n", escape(typ))
			if res.Description != "" {
				fmt.Fprintf(&md, "%s\n\n", escape(res.Description))
			}
			for _, group := range []struct {
				name   string
				fields map[string]Field
			}{{"Входы", res.Fields}, {"Выходы", res.Outputs}} {
				if len(group.fields) == 0 {
					continue
				}
				fmt.Fprintf(&md, "%s\n\n", group.name)
				fields := make([]string, 0, len(group.fields))
				for k := range group.fields {
					fields = append(fields, k)
				}
				sort.Strings(fields)
				for _, k := range fields {
					writeFieldReference(&md, k, group.fields[k], "", escape)
				}
				md.WriteString("\n")
			}
			for _, example := range res.Examples {
				md.WriteString("Пример HCL\n\n")
				for _, line := range strings.Split(strings.TrimSpace(example), "\n") {
					fmt.Fprintf(&md, "    %s\n", line)
				}
				md.WriteString("\n")
			}
		}
	}
	data, err := json.MarshalIndent(r.Schemas, "", "  ")
	if err != nil {
		return r, err
	}
	for name, content := range map[string][]byte{"index.md": []byte(strings.TrimRight(md.String(), "\n") + "\n"), "schemas.json": data} {
		f, err := os.CreateTemp(target, ".reference-*")
		if err != nil {
			return r, err
		}
		tmp := f.Name()
		if _, err = f.Write(content); err != nil {
			f.Close()
			os.Remove(tmp)
			return r, err
		}
		if err = f.Close(); err == nil {
			err = os.Rename(tmp, filepath.Join(target, name))
		}
		os.Remove(tmp)
		if err != nil {
			return r, err
		}
	}
	return r, nil
}

func writeFieldReference(md *strings.Builder, name string, f Field, indent string, escape func(string) string) {
	fmt.Fprintf(md, "%s- `%s` — `%s`", indent, escape(name), escape(f.Type))
	if f.Required {
		md.WriteString(", обязательно")
	}
	if sensitive(f) {
		md.WriteString(", чувствительное значение, используйте `secret`")
	} else if f.HasDefault {
		if value, err := json.Marshal(f.Default); err == nil {
			fmt.Fprintf(md, ", по умолчанию `%s`", escape(string(value)))
		}
	}
	if f.Description != "" {
		fmt.Fprintf(md, ", %s", escape(f.Description))
	}
	md.WriteString("\n")
	keys := make([]string, 0, len(f.Fields))
	for key := range f.Fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		writeFieldReference(md, key, f.Fields[key], indent+"  ", escape)
	}
	if f.Element != nil {
		writeFieldReference(md, "элемент", *f.Element, indent+"  ", escape)
	}
}
