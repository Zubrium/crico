// Package coreconfig implements the mutually authenticated Core RPC transport.
package coreconfig

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	d "github.com/Zubrium/crico/cli/domain/coreconfig"
)

type Client struct {
	url, system, token string
	http               *http.Client
}
type Options struct {
	URL, SystemID, CAFile, CertificateFile, KeyFile, Token string
	Timeout                                                time.Duration
}

func New(o Options) (*Client, error) {
	u, e := url.Parse(o.URL)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") ||
		o.SystemID == "" || o.Token == "" || o.CAFile == "" || o.CertificateFile == "" || o.KeyFile == "" || o.Timeout <= 0 {
		return nil, errors.New("explicit HTTPS, system identity, credentials and timeout are required")
	}
	pem, e := os.ReadFile(o.CAFile)
	if e != nil {
		return nil, errors.New("cannot read CA")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("invalid CA")
	}
	cert, e := tls.LoadX509KeyPair(o.CertificateFile, o.KeyFile)
	if e != nil {
		return nil, errors.New("invalid client certificate")
	}
	u.Path = "/rpc"
	tr := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, Certificates: []tls.Certificate{cert}}}
	return &Client{url: u.String(), system: o.SystemID, token: o.Token, http: &http.Client{Transport: tr, Timeout: o.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) Call(ctx context.Context, method string, params map[string]any, out any) error {
	params["system_id"] = c.system
	body, e := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "1", "method": method, "params": params})
	if e != nil {
		return errors.New("invalid request")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if e != nil {
		return errors.New("invalid endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, e := c.http.Do(req)
	if e != nil {
		return errors.New("RPC transport failed")
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 8<<20+1))
	if e != nil || len(b) > 8<<20 || res.StatusCode != 200 {
		return errors.New("invalid RPC response")
	}
	var reply struct {
		Version string          `json:"jsonrpc"`
		ID      string          `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Data struct {
				Code string `json:"code"`
			} `json:"data"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &reply) != nil || reply.Version != "2.0" || reply.ID != "1" {
		return errors.New("invalid RPC response")
	}
	if reply.Error != nil {
		switch reply.Error.Data.Code {
		case "DENIED", "INVALID", "CONFLICT", "OUTCOME_UNKNOWN", "UNAVAILABLE":
			return fmt.Errorf("Core RPC: %s", reply.Error.Data.Code)
		}
		return errors.New("Core RPC: CONTRACT_ERROR")
	}
	if len(reply.Result) == 0 || json.Unmarshal(reply.Result, out) != nil {
		return errors.New("invalid RPC result")
	}
	return nil
}
func (c *Client) Describe(ctx context.Context) (d.Description, error) {
	var v d.Description
	e := c.Call(ctx, "describe", map[string]any{}, &v)
	if e == nil && v.SystemID != c.system {
		e = errors.New("system identity mismatch")
	}
	return v, e
}
func (c *Client) Read(ctx context.Context, q d.ReadRequest) (json.RawMessage, error) {
	var v json.RawMessage
	e := c.Call(ctx, "read", map[string]any{"read": q}, &v)
	return v, e
}
func (c *Client) Plan(ctx context.Context, rs []d.Resource) ([]d.Planned, error) {
	var v []d.Planned
	e := c.Call(ctx, "plan", map[string]any{"resources": rs}, &v)
	return v, e
}
func (c *Client) Apply(ctx context.Context, r d.Resource, permission string) (d.Receipt, error) {
	var v d.Receipt
	e := c.Call(ctx, "apply", map[string]any{"apply": map[string]any{"resource": r, "permission": permission}}, &v)
	return v, e
}
