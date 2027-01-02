package corecommand

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	d "github.com/Zubrium/crico/cli/domain/coreconfig"
)

func testCredentials(t *testing.T, dir string) (*tls.Config, string, string, string) {
	t.Helper()
	now := time.Now()
	key := func() *ecdsa.PrivateKey {
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		return k
	}
	caKey := key()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	caDER, e := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if e != nil {
		t.Fatal(e)
	}
	write := func(name, typ string, der []byte) string {
		p := filepath.Join(dir, name)
		if e := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0600); e != nil {
			t.Fatal(e)
		}
		return p
	}
	caPath := write("ca.pem", "CERTIFICATE", caDER)
	pool := x509.NewCertPool()
	parsedCA, e := x509.ParseCertificate(caDER)
	if e != nil {
		t.Fatal(e)
	}
	pool.AddCert(parsedCA)
	leaf := func(n int64, usage x509.ExtKeyUsage) (tls.Certificate, string, string) {
		k := key()
		cert := &x509.Certificate{SerialNumber: big.NewInt(n), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
		der, e := x509.CreateCertificate(rand.Reader, cert, ca, &k.PublicKey, caKey)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := x509.MarshalECPrivateKey(k)
		if e != nil {
			t.Fatal(e)
		}
		cp := write(big.NewInt(n).String()+".pem", "CERTIFICATE", der)
		kp := write(big.NewInt(n).String()+".key", "EC PRIVATE KEY", raw)
		pair, e := tls.LoadX509KeyPair(cp, kp)
		if e != nil {
			t.Fatal(e)
		}
		return pair, cp, kp
	}
	server, _, _ := leaf(2, x509.ExtKeyUsageServerAuth)
	_, certPath, keyPath := leaf(3, x509.ExtKeyUsageClientAuth)
	return &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, Certificates: []tls.Certificate{server}}, caPath, certPath, keyPath
}

func TestCommandsAgainstMutualTLS(t *testing.T) {
	dir := t.TempDir()
	tlsConfig, ca, cert, key := testCredentials(t, dir)
	var applies int
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing authentication")
			http.Error(w, "denied", 403)
			return
		}
		var q struct {
			Method string `json:"method"`
			Params struct {
				System    string       `json:"system_id"`
				Resources []d.Resource `json:"resources"`
				Apply     struct {
					Resource d.Resource `json:"resource"`
				} `json:"apply"`
			} `json:"params"`
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Params.System != "system" {
			t.Error("bad request")
			return
		}
		var result any
		switch q.Method {
		case "describe":
			result = d.Description{SystemID: "system", Resources: map[string]d.Descriptor{"thing": {SchemaDigest: "schema", Fields: map[string]d.Field{"name": {Type: "string"}}, Outputs: map[string]d.Field{"id": {Type: "string"}}}}}
		case "plan":
			plans := []d.Planned{}
			for _, res := range q.Params.Resources {
				plans = append(plans, d.Planned{Address: res.Address, OperationID: res.OperationID, SchemaDigest: "schema", Permission: "signed", Action: "create"})
			}
			result = plans
		case "apply":
			applies++
			res := q.Params.Apply.Resource
			result = d.Receipt{Address: res.Address, OperationID: res.OperationID, Status: "succeeded"}
		default:
			t.Error("unexpected method")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": "1", "result": result})
	}))
	server.TLS = tlsConfig
	server.StartTLS()
	defer server.Close()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if e := os.WriteFile(p, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		return p
	}
	env := write(".env", "TOKEN=test-token\nSECRET=private-value\n")
	source := write("main.hcl", `resource "thing" "one" {
 intent = "manage"
 name = secret("SECRET")
}`)
	plan := filepath.Join(dir, "plan.json")
	common := []string{"--url", server.URL, "--system", "system", "--ca", ca, "--cert", cert, "--key", key, "--token-env", "TOKEN", "--env-file", env, "--timeout", "5s"}
	run := func(command string, extra ...string) (int, string, string) {
		var out, err bytes.Buffer
		code := Run(context.Background(), append(append([]string{command}, common...), extra...), &out, &err)
		return code, out.String(), err.String()
	}
	code, out, err := run("plan", "--file", source, "--out", plan)
	if code != 0 {
		t.Fatal(code, out, err)
	}
	raw, e := os.ReadFile(plan)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(raw)+out+err, "private-value") || strings.Contains(string(raw)+out+err, "test-token") {
		t.Fatal("secret disclosed")
	}
	code, out, err = run("apply", "--file", source, "--plan", plan, "--yes")
	if code != 0 || applies != 1 {
		t.Fatal(code, out, err, applies)
	}
	code, out, err = run("apply", "--file", source, "--plan", plan, "--yes")
	if code != 0 || applies != 1 {
		t.Fatal(code, out, err, applies)
	}
	write(".env", "TOKEN=test-token\nSECRET=changed-value\n")
	code, out, err = run("apply", "--file", source, "--plan", plan, "--yes")
	if code == 0 || applies != 1 {
		t.Fatal("changed input accepted", out, err)
	}
}

func TestHelpAndUnknownCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{{[]string{"--help"}, 0}, {[]string{"plan", "--help"}, 0}, {[]string{"unknown"}, 2}} {
		var out, err bytes.Buffer
		if code := Run(context.Background(), tc.args, &out, &err); code != tc.code {
			t.Fatalf("%v: %d", tc.args, code)
		}
	}
}
