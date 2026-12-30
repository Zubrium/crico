package transport

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

type Endpoint struct {
	Socket, URL, Token, CAFile    string
	BasicUser, BasicPassword      string
	Headers                       http.Header
	ClientCertFile, ClientKeyFile string
}
type RPCError struct {
	Code           string
	Category       string
	Retryable      bool
	Recommendation string
	Context        map[string]string
}

func (e *RPCError) Error() string { return "RPC: " + e.Code }

var safeCode = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

func Call(ctx context.Context, socket, method string, params any, dst any) error {
	return CallEndpoint(ctx, Endpoint{Socket: socket}, method, params, dst)
}
func CallEndpoint(ctx context.Context, ep Endpoint, method string, params any, dst any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "1", "method": method, "params": params})
	if err != nil {
		return err
	}
	res, err := request(ctx, ep, http.MethodPost, "/rpc", bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var reply struct {
		Version string          `json:"jsonrpc"`
		ID      string          `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Data struct {
				Code           string            `json:"code"`
				Category       string            `json:"category"`
				Retryable      bool              `json:"retryable"`
				Recommendation string            `json:"recommendation"`
				Context        map[string]string `json:"context"`
			} `json:"data"`
		} `json:"error"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if err != nil || len(data) > 1<<20 || res.StatusCode != 200 || json.Unmarshal(data, &reply) != nil || reply.Version != "2.0" || reply.ID != "1" {
		return errors.New("invalid RPC reply")
	}
	if reply.Error != nil {
		if len(reply.Result) > 0 {
			return errors.New("ambiguous RPC reply")
		}
		code := reply.Error.Data.Code
		if !safeCode.MatchString(code) {
			code = "CONTRACT_ERROR"
		}
		return &RPCError{Code: code, Category: reply.Error.Data.Category, Retryable: reply.Error.Data.Retryable,
			Recommendation: reply.Error.Data.Recommendation, Context: reply.Error.Data.Context}
	}
	if len(reply.Result) == 0 || bytes.Equal(reply.Result, []byte("null")) {
		return fmt.Errorf("missing RPC result")
	}
	return json.Unmarshal(reply.Result, dst)
}

func request(ctx context.Context, ep Endpoint, method, path string, body io.Reader, length int64) (*http.Response, error) {
	target := "http://unix" + path
	tr := &http.Transport{DisableKeepAlives: true}
	if (ep.Socket == "") == (ep.URL == "") {
		return nil, errors.New("exactly one transport required")
	}
	if ep.Socket != "" {
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", ep.Socket)
		}
	} else {
		u, err := url.Parse(ep.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" && u.Path != "/rpc" {
			return nil, errors.New("invalid HTTPS endpoint")
		}
		u.Path = path
		target = u.String()
		tc := &tls.Config{MinVersion: tls.VersionTLS12}
		if (ep.ClientCertFile == "") != (ep.ClientKeyFile == "") {
			return nil, errors.New("client certificate and key required")
		}
		if ep.ClientCertFile != "" {
			cert, err := tls.LoadX509KeyPair(ep.ClientCertFile, ep.ClientKeyFile)
			if err != nil {
				return nil, errors.New("invalid client certificate")
			}
			tc.Certificates = []tls.Certificate{cert}
		}
		if ep.CAFile != "" {
			pem, err := os.ReadFile(ep.CAFile)
			if err != nil {
				return nil, errors.New("cannot read CA file")
			}
			pool, err := x509.SystemCertPool()
			if err != nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pem) {
				return nil, errors.New("invalid CA file")
			}
			tc.RootCAs = pool
		}
		tr.TLSClientConfig = tc
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if length >= 0 {
		req.ContentLength = length
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	} else {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	for key, values := range ep.Headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	if ep.BasicUser != "" || ep.BasicPassword != "" {
		req.SetBasicAuth(ep.BasicUser, ep.BasicPassword)
	}
	if ep.Token != "" {
		req.Header.Set("Authorization", "Bearer "+ep.Token)
	}
	timeout := 10 * time.Second
	if method == http.MethodPut {
		timeout = 15 * time.Minute
	}
	client := http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(req)
}

var uploadPath = regexp.MustCompile(`^/files/[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)

func Upload(ctx context.Context, ep Endpoint, path string, body io.Reader, size int64) error {
	if !uploadPath.MatchString(path) || size < 0 {
		return errors.New("invalid upload")
	}
	res, err := request(ctx, ep, http.MethodPut, path, body, size)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return errors.New("file upload rejected")
	}
	return nil
}
