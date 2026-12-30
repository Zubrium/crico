// Package presentation exposes the SDK through its HTTP JSON-RPC interface.
package presentation

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/Zubrium/crico/sdk/domain"
)

// Core is implemented by application.Server.
type Core interface {
	HandleRPC(context.Context, string, domain.Params, domain.AccessRequest) (any, *domain.RPCFailure)
	StageUpload(context.Context, string, domain.AccessRequest, io.Reader, int64) string
	Observe(context.Context, domain.Observation)
	Close(context.Context) error
}

type Server struct {
	core Core
	http *http.Server
}

// NewServer attaches a core to an HTTP listener. Middleware must not return nil.
func NewServer(core Core, middleware ...func(http.Handler) http.Handler) (*Server, error) {
	if core == nil {
		return nil, errors.New("core required")
	}
	s := &Server{core: core}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /rpc", s.rpc)
	mux.HandleFunc("PUT /files/{ticket}", s.upload)
	var handler http.Handler = mux
	for i := len(middleware) - 1; i >= 0; i-- {
		if middleware[i] == nil {
			return nil, errors.New("nil HTTP middleware")
		}
		handler = middleware[i](handler)
		if handler == nil {
			return nil, errors.New("invalid HTTP middleware")
		}
	}
	s.http = &http.Server{Handler: s.observeHTTP(handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	return s, nil
}

func (s *Server) Handler() http.Handler { return s.http.Handler }

type handledKey struct{}

func (s *Server) observeHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		bytes := make([]byte, 16)
		if _, err := rand.Read(bytes); err != nil {
			http.Error(w, "request unavailable", http.StatusInternalServerError)
			return
		}
		id := hex.EncodeToString(bytes)
		w.Header().Set("X-Crico-Request-ID", id)
		handled := false
		ctx := context.WithValue(domain.WithRequestID(r.Context(), id), handledKey{}, &handled)
		next.ServeHTTP(w, r.WithContext(ctx))
		if !handled {
			s.core.Observe(ctx, domain.Observation{Kind: "http", State: "rejected", Code: "HTTP_REQUEST_REJECTED", Duration: time.Since(start)})
		}
	})
}

func markHandled(ctx context.Context) {
	if handled, ok := ctx.Value(handledKey{}).(*bool); ok {
		*handled = true
	}
}

func evidence(r *http.Request) domain.AccessRequest {
	transport := "unix"
	if r.TLS != nil {
		transport = "https"
	}
	return domain.AccessRequest{Transport: transport, RemoteAddr: r.RemoteAddr, Headers: domain.Headers(r.Header.Clone()), TLS: r.TLS}
}

func (s *Server) rpc(w http.ResponseWriter, r *http.Request) {
	markHandled(r.Context())
	w.Header().Set("Content-Type", "application/json")
	started := time.Now()
	out := map[string]any{"jsonrpc": "2.0", "id": nil}
	defer func() { _ = json.NewEncoder(w).Encode(out) }()
	var q struct {
		Version string        `json:"jsonrpc"`
		ID      string        `json:"id"`
		Method  string        `json:"method"`
		Params  domain.Params `json:"params"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF || q.Version != "2.0" || q.ID == "" || q.Method == "" {
		s.core.Observe(r.Context(), domain.Observation{Kind: "rpc", State: "failed", Code: "INVALID_REQUEST", Duration: time.Since(started)})
		failure := domain.DescribeError("INVALID_REQUEST", q.Method, q.Params.ProjectID, q.Params.Address)
		out["error"] = map[string]any{"code": -32600, "message": failure.Code, "data": failure}
		return
	}
	out["id"] = q.ID
	result, failure := s.core.HandleRPC(r.Context(), q.Method, q.Params, evidence(r))
	if failure != nil {
		out["error"] = map[string]any{"code": failure.Number, "message": failure.Details.Code, "data": failure.Details}
		return
	}
	out["result"] = result
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	markHandled(r.Context())
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(15 * time.Minute)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	code := s.core.StageUpload(r.Context(), r.PathValue("ticket"), evidence(r), r.Body, r.ContentLength)
	switch code {
	case "":
		w.WriteHeader(http.StatusNoContent)
	case "INVALID_TICKET":
		http.Error(w, "invalid ticket", http.StatusForbidden)
	case "ACCESS_DENIED", "ACCESS_CHECK_FAILED":
		http.Error(w, "access denied", http.StatusForbidden)
	case "INVALID_SIZE":
		http.Error(w, "size mismatch", http.StatusBadRequest)
	case "INVALID_DIGEST":
		http.Error(w, "digest mismatch", http.StatusBadRequest)
	default:
		http.Error(w, "upload failed", http.StatusInternalServerError)
	}
}

// ServeTLS requires a certificate and TLS 1.2 or newer.
func (s *Server) ServeTLS(l net.Listener, config *tls.Config) error {
	if config == nil || len(config.Certificates) == 0 && config.GetCertificate == nil && config.GetConfigForClient == nil {
		return errors.New("TLS certificate required")
	}
	c := config.Clone()
	if c.MinVersion == 0 {
		c.MinVersion = tls.VersionTLS12
	}
	if c.MinVersion < tls.VersionTLS12 {
		return errors.New("TLS 1.2 or newer required")
	}
	err := s.http.Serve(tls.NewListener(l, c))
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Serve accepts only Unix listeners.
func (s *Server) Serve(l net.Listener) error {
	if l.Addr().Network() != "unix" {
		return errors.New("private unix socket required")
	}
	err := s.http.Serve(l)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Stop stops accepting requests and waits for accepted operations.
func (s *Server) Stop(ctx context.Context) error {
	if err := s.http.Shutdown(ctx); err != nil {
		return err
	}
	return s.core.Close(ctx)
}
