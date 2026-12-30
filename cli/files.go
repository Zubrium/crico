package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zubrium/crico/cli/internal/config"
	"github.com/Zubrium/crico/cli/internal/transport"
)

type FileReference struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

func (f FileReference) descriptor() map[string]any {
	return map[string]any{"sha256": f.SHA256, "size": f.Size}
}

func (e Engine) openFile(path string) (*os.File, error) {
	root, err := filepath.Abs(e.Dir)
	if err != nil {
		return nil, fmt.Errorf("file unavailable")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, fmt.Errorf("file unavailable")
	}
	for _, allowed := range append([]string{root}, e.FileDirs...) {
		allowed, err = filepath.Abs(allowed)
		if err != nil {
			continue
		}
		allowed, err = filepath.EvalSymlinks(allowed)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(allowed, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		dir, err := os.OpenRoot(allowed)
		if err != nil {
			continue
		}
		f, err := dir.Open(rel)
		dir.Close()
		if err != nil {
			continue
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return nil, fmt.Errorf("invalid file")
		}
		return f, nil
	}
	return nil, fmt.Errorf("file outside allowed directories")
}

func (e Engine) describeFile(path string) (FileReference, error) {
	f, err := e.openFile(path)
	if err != nil {
		return FileReference{}, err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, f)
	if err != nil {
		return FileReference{}, fmt.Errorf("file read failed")
	}
	return FileReference{Path: path, SHA256: hex.EncodeToString(hash.Sum(nil)), Size: n}, nil
}

func (e Engine) uploadFiles(ctx context.Context, c config.Config, s Schema, project string, step Step, params map[string]any) error {
	if len(step.Files) == 0 {
		return nil
	}
	p := make(map[string]any, len(params))
	for k, v := range params {
		p[k] = v
	}
	var reply struct {
		Tickets map[string]string `json:"tickets"`
	}
	if err := e.call(ctx, c, step.Service, "changes.prepare", p, &reply); err != nil {
		return err
	}
	ep, err := e.endpoint(ctx, c, step.Service, "files.upload", p)
	if err != nil {
		return err
	}
	for name, ref := range step.Files {
		ticket := reply.Tickets[name]
		if !strings.HasPrefix(ticket, "/files/") || strings.ContainsAny(strings.TrimPrefix(ticket, "/files/"), "/?#") {
			return fmt.Errorf("invalid upload ticket")
		}
		f, err := e.openFile(ref.Path)
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, f)
		if err != nil || n != ref.Size || hex.EncodeToString(hash.Sum(nil)) != ref.SHA256 {
			f.Close()
			return fmt.Errorf("file changed; build a new plan")
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			f.Close()
			return err
		}
		err = transport.Upload(ctx, ep, ticket, f, ref.Size)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
