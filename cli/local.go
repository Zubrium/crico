package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
)

type FormatResult struct {
	Files   []string `json:"files"`
	Changed []string `json:"changed"`
}

// Format formats local HCL files. Check mode never writes.
func (e Engine) Format(ctx context.Context, check bool) (FormatResult, error) {
	var out FormatResult
	entries, err := os.ReadDir(e.Dir)
	if err != nil {
		return out, err
	}
	type edit struct {
		path          string
		before, after []byte
		mode          os.FileMode
	}
	edits := []edit{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".hcl") {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return out, fmt.Errorf("HCL symlink: %s", entry.Name())
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		path := filepath.Join(e.Dir, entry.Name())
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return out, fmt.Errorf("invalid HCL file: %s", entry.Name())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return out, err
		}
		formatted := hclwrite.Format(data)
		out.Files = append(out.Files, entry.Name())
		if !bytes.Equal(data, formatted) {
			out.Changed = append(out.Changed, entry.Name())
			edits = append(edits, edit{path, data, formatted, info.Mode().Perm()})
		}
	}
	if check {
		return out, nil
	}
	// Check the whole set before replacing any file.
	for _, ed := range edits {
		current, err := os.ReadFile(ed.path)
		if err != nil || !bytes.Equal(current, ed.before) {
			return out, fmt.Errorf("file changed: %s", ed.path)
		}
	}
	for _, ed := range edits {
		f, err := os.CreateTemp(filepath.Dir(ed.path), ".crico-format-*")
		if err != nil {
			return out, err
		}
		tmp := f.Name()
		if err = f.Chmod(ed.mode); err == nil {
			_, err = f.Write(ed.after)
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(tmp, ed.path)
		}
		os.Remove(tmp)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// Diff builds a read-only plan for reviewing changes.
func (e Engine) Diff(ctx context.Context) (Report, error) { return e.Plan(ctx) }

// Inspect retrieves an operation from its owning service.
func (e Engine) Inspect(ctx context.Context, service, id string) (Operation, error) {
	var op Operation
	if id == "" {
		return op, fmt.Errorf("operation ID required")
	}
	c, s, err := e.service(ctx, service)
	if err != nil {
		return op, err
	}
	p := common(s, c.Project)
	p["operation_id"] = id
	err = e.call(ctx, c, service, "operations.status", p, &op)
	return op, err
}
