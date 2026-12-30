package sdk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

// Upload identifies a file within one approved operation. A FileStore must
// stage verified content atomically and make repeated Stage calls idempotent.
type FileStore interface {
	Stage(context.Context, Upload, io.Reader) error
	Open(context.Context, Upload) (io.ReadCloser, error)
}

type uploadTicket struct {
	Upload
	Expires int64 `json:"expires"`
}

func (s *Server) fileRefs(p params) (map[string]Upload, error) {
	typ, _, ok := strings.Cut(p.Address, ".")
	entry, found := s.types[typ]
	if !ok || !found {
		return nil, ErrConflict
	}
	refs := map[string]Upload{}
	for name, field := range entry.resource.Fields {
		if field.Type != "file" {
			continue
		}
		v, exists := p.Inputs[name]
		if !exists || v == nil {
			continue
		}
		if field.Validate(v, name) != nil {
			return nil, ErrConflict
		}
		m := v.(map[string]any)
		var size int64
		switch n := m["size"].(type) {
		case float64:
			size = int64(n)
		case int:
			size = int64(n)
		case int64:
			size = n
		default:
			return nil, ErrConflict
		}
		if size > s.maxFileSize {
			return nil, ErrConflict
		}
		refs[name] = Upload{ServiceID: s.id, ProjectID: p.ProjectID, Address: p.Address, RunID: p.RunID, StepID: p.StepID, Key: p.Key, Field: name, SHA256: m["sha256"].(string), Size: size}
	}
	return refs, nil
}

func (s *Server) ticket(u Upload) string {
	b, _ := json.Marshal(uploadTicket{Upload: u, Expires: time.Now().Add(15 * time.Minute).Unix()})
	mac := hmac.New(sha256.New, s.uploadKey)
	_, _ = mac.Write(b)
	return base64.RawURLEncoding.EncodeToString(b) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) parseTicket(raw string) (Upload, bool) {
	var t uploadTicket
	if len(s.uploadKey) < 32 || len(raw) > 8192 {
		return t.Upload, false
	}
	body, signature, ok := strings.Cut(raw, ".")
	if !ok {
		return t.Upload, false
	}
	b, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return t.Upload, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return t.Upload, false
	}
	mac := hmac.New(sha256.New, s.uploadKey)
	_, _ = mac.Write(b)
	if !hmac.Equal(sig, mac.Sum(nil)) || json.Unmarshal(b, &t) != nil || t.Expires <= time.Now().Unix() || t.ServiceID != s.id {
		return t.Upload, false
	}
	return t.Upload, true
}

func (s *Server) prepareFiles(p params) (any, error) {
	if s.files == nil || p.RunID == "" || p.StepID == "" || p.Key == "" {
		return nil, ErrUnsupported
	}
	refs, err := s.fileRefs(p)
	if err != nil || len(refs) == 0 {
		return nil, ErrConflict
	}
	tickets := map[string]string{}
	for name, ref := range refs {
		tickets[name] = "/files/" + s.ticket(ref)
	}
	return map[string]any{"tickets": tickets}, nil
}

// upload authorizes the PUT before reading the body. The product only sees
// content after its length and digest have both been verified.
func (s *Server) stagedFiles(ctx context.Context, p params) (map[string]Upload, error) {
	refs, err := s.fileRefs(p)
	if err != nil {
		return nil, err
	}
	if len(refs) > 0 && s.files == nil {
		return nil, ErrUnsupported
	}
	for _, ref := range refs {
		f, err := s.files.Open(ctx, ref)
		if err != nil {
			return nil, ErrConflict
		}
		if err = f.Close(); err != nil {
			return nil, ErrConflict
		}
	}
	return refs, nil
}

// StageUpload checks the ticket and access before reading or storing content.
func (s *Server) StageUpload(ctx context.Context, ticket string, evidence AccessRequest, body io.Reader, length int64) string {
	started := time.Now()
	observation := Observation{Kind: "upload", Method: "files.upload", State: "failed", Code: "UPLOAD_REJECTED"}
	defer func() { observation.Duration = time.Since(started); s.observe(ctx, observation) }()
	ref, ok := s.parseTicket(ticket)
	if !ok || s.files == nil {
		return "INVALID_TICKET"
	}
	p := params{ProjectID: ref.ProjectID, Address: ref.Address, RunID: ref.RunID, StepID: ref.StepID, Key: ref.Key, FileSHA256: ref.SHA256, FileSize: ref.Size, FileField: ref.Field}
	observation.ProjectID, observation.Address, observation.RunID, observation.StepID = ref.ProjectID, ref.Address, ref.RunID, ref.StepID
	authorized, code := s.authorize(ctx, evidence, "files.upload", p)
	if code != "" {
		observation.Code = code
		return code
	}
	if length >= 0 && length != ref.Size {
		return "INVALID_SIZE"
	}
	f, err := os.CreateTemp("", "crico-upload-*")
	if err != nil {
		return "UPLOAD_FAILED"
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, ref.Size+1))
	if err != nil || n != ref.Size || hex.EncodeToString(hash.Sum(nil)) != ref.SHA256 {
		return "INVALID_DIGEST"
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return "UPLOAD_FAILED"
	}
	if err = s.files.Stage(authorized, ref, f); err != nil {
		return "UPLOAD_FAILED"
	}
	observation.State, observation.Code = "succeeded", ""
	return ""
}
