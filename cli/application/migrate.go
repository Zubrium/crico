package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	config "github.com/Zubrium/crico/cli/domain"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

type MigrationRule struct {
	ID      string                       `json:"id"`
	From    string                       `json:"from_version"`
	To      string                       `json:"to_version"`
	Renames map[string]map[string]string `json:"renames"`
}
type MigrationEdit struct {
	File        string `json:"file"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Replacement string `json:"replacement"`
	Description string `json:"description"`
	Stage       int    `json:"stage"`
}
type MigrationPlan struct {
	ID           string            `json:"id"`
	Project      string            `json:"project_id"`
	Service      string            `json:"service"`
	From         string            `json:"from"`
	To           string            `json:"to"`
	ServiceID    string            `json:"service_id"`
	SchemaDigest string            `json:"schema_digest"`
	Rules        []string          `json:"rules"`
	Hashes       map[string]string `json:"hashes"`
	Edits        []MigrationEdit   `json:"edits"`
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

func hashBytes(b []byte) string          { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func migrationID(p MigrationPlan) string { p.ID = ""; b, _ := json.Marshal(p); return hashBytes(b) }

// MigrationPlan builds a local, validated edit set. Only declarative field
// renames are supported, and expressions are preserved byte for byte.
func (e Engine) MigrationPlan(ctx context.Context, service, from, to string) (MigrationPlan, error) {
	p := MigrationPlan{Service: service, From: from, To: to, Hashes: map[string]string{}}
	c, err := e.load()
	if err != nil {
		return p, err
	}
	p.Project = c.Project
	if c.Services[service].Version != from || from == "" || to == "" || from == to {
		return p, fmt.Errorf("invalid migration versions")
	}
	var s Schema
	if err = e.call(ctx, c, service, "discovery", map[string]any{"api_versions": []string{"1"}}, &s); err != nil {
		return p, err
	}
	if s.ID == "" || s.API != "1" || s.Version != to || s.MaxParallelism <= 0 {
		return p, fmt.Errorf("target schema unavailable")
	}
	p.ServiceID = s.ID
	schemaBytes, _ := json.Marshal(s)
	p.SchemaDigest = hashBytes(schemaBytes)
	if c.Settings.Services[service].RecipientServiceID != "" && c.Settings.Services[service].RecipientServiceID != s.ID {
		return p, fmt.Errorf("service identity mismatch")
	}
	var reply struct {
		Migrations []MigrationRule `json:"migrations"`
	}
	if err = e.call(ctx, c, service, "migrations.list", map[string]any{"api_version": "1", "service_id": s.ID, "schema_version": s.Version, "project_id": c.Project, "from_version": from, "to_version": to}, &reply); err != nil {
		return p, err
	}
	// Count paths, stopping as soon as ambiguity is established.
	paths := [][]MigrationRule{}
	var visit func(string, []MigrationRule, map[string]bool)
	visit = func(v string, path []MigrationRule, seen map[string]bool) {
		if len(paths) > 1 {
			return
		}
		if v == to {
			paths = append(paths, append([]MigrationRule(nil), path...))
			return
		}
		if seen[v] {
			return
		}
		seen[v] = true
		for _, rule := range reply.Migrations {
			if rule.From == v {
				visit(rule.To, append(path, rule), seen)
			}
		}
		delete(seen, v)
	}
	visit(from, nil, map[string]bool{})
	if len(paths) != 1 {
		return p, fmt.Errorf("migration path is missing or ambiguous")
	}
	entries, err := os.ReadDir(e.Dir)
	if err != nil {
		return p, err
	}
	candidate := map[string][]byte{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".hcl") {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return p, fmt.Errorf("HCL symlink")
		}
		b, err := os.ReadFile(filepath.Join(e.Dir, entry.Name()))
		if err != nil {
			return p, err
		}
		p.Hashes[entry.Name()] = hashBytes(b)
		candidate[entry.Name()] = b
	}
	for stage, rule := range paths[0] {
		p.Rules = append(p.Rules, rule.ID)
		for file, b := range candidate {
			f, diags := hclsyntax.ParseConfig(b, file, hcl.Pos{Line: 1, Column: 1})
			if diags.HasErrors() {
				return p, fmt.Errorf("invalid HCL in %s", file)
			}
			edits := []MigrationEdit{}
			for _, block := range f.Body.(*hclsyntax.Body).Blocks {
				if block.Type == "service" && len(block.Labels) == 1 && block.Labels[0] == service {
					a := block.Body.Attributes["schema_version"]
					if a == nil {
						return p, fmt.Errorf("missing schema version")
					}
					v := a.Expr.Range()
					replacement := string(hclwrite.TokensForValue(cty.StringVal(rule.To)).Bytes())
					edits = append(edits, MigrationEdit{File: file, Start: v.Start.Byte, End: v.End.Byte, Replacement: replacement, Description: "schema_version " + rule.From + " → " + rule.To})
				}
				if block.Type != "resource" || len(block.Labels) != 2 {
					continue
				}
				a := block.Body.Attributes["service"]
				if a == nil {
					continue
				}
				v, d := a.Expr.Value(nil)
				if d.HasErrors() || v.Type() != cty.String || !v.IsKnown() || v.IsNull() || v.AsString() != service {
					continue
				}
				names := rule.Renames[block.Labels[0]]
				for old, newName := range names {
					if !identifier.MatchString(old) || !identifier.MatchString(newName) {
						return p, fmt.Errorf("unsupported migration field")
					}
					attr := block.Body.Attributes[old]
					if attr == nil {
						continue
					}
					if _, exists := block.Body.Attributes[newName]; exists {
						return p, fmt.Errorf("migration field collision in %s", file)
					}
					r := attr.NameRange
					edits = append(edits, MigrationEdit{File: file, Start: r.Start.Byte, End: r.End.Byte, Replacement: newName, Description: block.Labels[0] + "." + block.Labels[1] + ": " + old + " → " + newName})
				}
			}
			sort.Slice(edits, func(i, j int) bool { return edits[i].Start > edits[j].Start })
			last := len(b)
			for _, ed := range edits {
				if ed.End > last || ed.Start < 0 {
					return p, fmt.Errorf("overlapping edits")
				}
				b = append(append(append([]byte{}, b[:ed.Start]...), []byte(ed.Replacement)...), b[ed.End:]...)
				last = ed.Start
				ed.Stage = stage
				p.Edits = append(p.Edits, ed)
			}
			candidate[file] = b
		}
	}
	sort.Slice(p.Edits, func(i, j int) bool {
		a, b := p.Edits[i], p.Edits[j]
		if a.Stage != b.Stage {
			return a.Stage < b.Stage
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Start > b.Start
	})
	if err = e.validateMigration(ctx, c, candidate); err != nil {
		return p, err
	}
	p.ID = migrationID(p)
	return p, nil
}

func (e Engine) validateMigration(ctx context.Context, c config.Config, files map[string][]byte) error {
	dir, err := os.MkdirTemp("", "crico-migration-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	yaml, err := os.ReadFile(filepath.Join(e.Dir, "crico.yaml"))
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "crico.yaml"), yaml, 0600); err != nil {
		return err
	}
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	connections := map[string]Connection{}
	for name, conn := range c.Settings.Services {
		if conn.Socket != "" && !filepath.IsAbs(conn.Socket) {
			old := conn.Socket
			conn.Socket, err = filepath.Abs(filepath.Join(e.Dir, conn.Socket))
			if err != nil {
				return err
			}
			if conn.CredentialAddress == old {
				conn.CredentialAddress = conn.Socket
			}
		}
		if conn.CAFile != "" && !filepath.IsAbs(conn.CAFile) {
			conn.CAFile, err = filepath.Abs(filepath.Join(e.Dir, conn.CAFile))
			if err != nil {
				return err
			}
		}
		for _, p := range []*string{&conn.ClientCertFile, &conn.ClientKeyFile} {
			if *p != "" && !filepath.IsAbs(*p) {
				*p, err = filepath.Abs(filepath.Join(e.Dir, *p))
				if err != nil {
					return err
				}
			}
		}
		connections[name] = conn
	}
	_, err = (Engine{Adapters: e.Adapters, Dir: dir, Connections: connections, Policies: e.Policies, SecretProviders: e.SecretProviders, SecretDirs: e.SecretDirs, CredentialProviders: e.CredentialProviders}).Validate(ctx)
	return err
}

// ApplyMigration requires the exact preview digest. All inputs are rechecked
// before replacing any file. A failed replacement attempts to restore files
// already replaced and reports any restoration failure.
func (e Engine) ApplyMigration(ctx context.Context, plan MigrationPlan, approval string) error {
	if approval == "" || approval != plan.ID || migrationID(plan) != plan.ID {
		return fmt.Errorf("migration approval mismatch")
	}
	fresh, err := e.MigrationPlan(ctx, plan.Service, plan.From, plan.To)
	if err != nil {
		return err
	}
	if !sameJSON(plan, fresh) {
		return fmt.Errorf("migration changed; review a new plan")
	}
	originals := map[string][]byte{}
	updated := map[string][]byte{}
	modes := map[string]os.FileMode{}
	for name, hash := range plan.Hashes {
		if filepath.Base(name) != name || !strings.HasSuffix(name, ".hcl") {
			return fmt.Errorf("invalid migration file")
		}
		path := filepath.Join(e.Dir, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("invalid migration file")
		}
		data, err := os.ReadFile(path)
		if err != nil || hashBytes(data) != hash {
			return fmt.Errorf("file changed: %s", name)
		}
		originals[name], updated[name], modes[name] = data, append([]byte(nil), data...), info.Mode().Perm()
	}
	for _, ed := range plan.Edits {
		data, ok := updated[ed.File]
		if !ok || ed.Start < 0 || ed.End < ed.Start || ed.End > len(data) {
			return fmt.Errorf("invalid migration edit")
		}
		updated[ed.File] = append(append(append([]byte{}, data[:ed.Start]...), []byte(ed.Replacement)...), data[ed.End:]...)
	}
	c, err := e.load()
	if err != nil {
		return err
	}
	if err = e.validateMigration(ctx, c, updated); err != nil {
		return err
	}
	type staged struct{ name, tmp string }
	files := []staged{}
	defer func() {
		for _, f := range files {
			os.Remove(f.tmp)
		}
	}()
	names := []string{}
	for name, b := range updated {
		if !bytes.Equal(b, originals[name]) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		f, err := os.CreateTemp(e.Dir, ".crico-migrate-*")
		if err != nil {
			return err
		}
		tmp := f.Name()
		files = append(files, staged{name, tmp})
		if err = f.Chmod(modes[name]); err == nil {
			_, err = f.Write(updated[name])
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	// Check all source files again after staging.
	for name, data := range originals {
		current, err := os.ReadFile(filepath.Join(e.Dir, name))
		if err != nil || !bytes.Equal(data, current) {
			return fmt.Errorf("file changed: %s", name)
		}
	}
	committed := []string{}
	for _, f := range files {
		if err = os.Rename(f.tmp, filepath.Join(e.Dir, f.name)); err != nil {
			for _, name := range committed {
				if restoreErr := os.WriteFile(filepath.Join(e.Dir, name), originals[name], modes[name]); restoreErr != nil {
					return fmt.Errorf("replacement failed and restoration of %s failed: %w", name, restoreErr)
				}
			}
			return fmt.Errorf("migration replacement failed: %w", err)
		}
		committed = append(committed, f.name)
	}
	return nil
}
