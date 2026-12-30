package sdk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Upload identifies a file within one approved operation. A FileStore must
// stage verified content atomically and make repeated Stage calls idempotent.
type Upload struct {
	ServiceID string `json:"service_id"`
	ProjectID string `json:"project_id"`
	Address   string `json:"address"`
	RunID     string `json:"run_id"`
	StepID    string `json:"step_id"`
	Key       string `json:"idempotency_key"`
	Field     string `json:"field"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
}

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
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	markHTTPHandled(r.Context())
	started := time.Now()
	observation := Observation{Kind: "upload", Method: "files.upload", State: "failed", Code: "UPLOAD_REJECTED"}
	defer func() {
		observation.Duration = time.Since(started)
		s.observe(r.Context(), observation)
	}()
	ref, ok := s.parseTicket(r.PathValue("ticket"))
	if !ok || s.files == nil {
		http.Error(w, "invalid ticket", http.StatusForbidden)
		return
	}
	p := params{ProjectID: ref.ProjectID, Address: ref.Address, RunID: ref.RunID, StepID: ref.StepID, Key: ref.Key, FileSHA256: ref.SHA256, FileSize: ref.Size, FileField: ref.Field}
	observation.ProjectID, observation.Address = ref.ProjectID, ref.Address
	observation.RunID, observation.StepID = ref.RunID, ref.StepID
	ctx, code := s.authorize(r, "files.upload", p)
	if code != "" {
		observation.Code = code
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if r.ContentLength >= 0 && r.ContentLength != ref.Size {
		http.Error(w, "size mismatch", http.StatusBadRequest)
		return
	}
	// Uploads can take longer than the ordinary RPC deadlines.
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(15 * time.Minute)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	f, err := os.CreateTemp("", "crico-upload-*")
	if err != nil {
		http.Error(w, "upload failed", http.StatusInternalServerError)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(r.Body, ref.Size+1))
	if err != nil || n != ref.Size || hex.EncodeToString(hash.Sum(nil)) != ref.SHA256 {
		http.Error(w, "digest mismatch", http.StatusBadRequest)
		return
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "upload failed", http.StatusInternalServerError)
		return
	}
	if err = s.files.Stage(ctx, ref, f); err != nil {
		http.Error(w, "upload failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	observation.State, observation.Code = "succeeded", ""
}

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
