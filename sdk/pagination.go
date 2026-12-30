package sdk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
)

type pageCursor struct {
	Scope  string `json:"scope"`
	Digest string `json:"digest"`
	Offset int    `json:"offset"`
}

func (s *Server) cursorScope(method string, p params) string {
	b, _ := json.Marshal([]string{s.id, method, p.ProjectID, p.RunID, p.SubscriberID})
	return string(b)
}

func (s *Server) signCursor(c pageCursor) string {
	b, _ := json.Marshal(c)
	mac := hmac.New(sha256.New, s.cursorKey)
	_, _ = mac.Write(b)
	return base64.RawURLEncoding.EncodeToString(b) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) readCursor(raw string) (pageCursor, error) {
	var c pageCursor
	if len(raw) > 4096 {
		return c, ErrConflict
	}
	body, sig, ok := strings.Cut(raw, ".")
	if !ok {
		return c, ErrConflict
	}
	b, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return c, ErrConflict
	}
	signature, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return c, ErrConflict
	}
	mac := hmac.New(sha256.New, s.cursorKey)
	_, _ = mac.Write(b)
	if !hmac.Equal(signature, mac.Sum(nil)) || json.Unmarshal(b, &c) != nil {
		return c, ErrConflict
	}
	return c, nil
}

// page binds a cursor to the complete, sorted snapshot. A changed selection
// invalidates the cursor instead of silently returning a partial inventory.
func page[T any](s *Server, method string, p params, items []T) (map[string]any, error) {
	if items == nil {
		items = []T{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return nil, ErrConflict
	}
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])
	scope := s.cursorScope(method, p)
	offset := 0
	if p.Cursor != "" {
		c, err := s.readCursor(p.Cursor)
		if err != nil || c.Scope != scope || c.Digest != digest || c.Offset <= 0 || c.Offset >= len(items) {
			return nil, ErrConflict
		}
		offset = c.Offset
	}
	end := offset + s.pageSize
	if end > len(items) {
		end = len(items)
	}
	var next any
	if end < len(items) {
		next = s.signCursor(pageCursor{Scope: scope, Digest: digest, Offset: end})
	}
	return map[string]any{"items": items[offset:end], "next_cursor": next}, nil
}
