package cli

import (
	"context"
	"errors"
	"testing"

	config "github.com/Zubrium/crico/cli/domain"
	transport "github.com/Zubrium/crico/cli/domain"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/stretchr/testify/require"
)

func TestSensitiveReferenceMustBeDirectAndDeclared(t *testing.T) {
	schemas := map[string]Schema{"issuer": {
		Resources:   map[string]Resource{"token": {Outputs: map[string]Field{"value": {Type: "string", Sensitive: true}}}},
		DataSources: map[string]Resource{"region": {Outputs: map[string]Field{"token": {Type: "string", Sensitive: true}}}},
	}}
	index := map[string]indexedBinding{
		"token.web":        {Service: "issuer", Binding: binding{Key: "key", Revision: "1"}},
		"data.region.west": {Service: "issuer"},
	}
	for _, tc := range []struct {
		expr    string
		allowed bool
	}{
		{"resource.token.web.outputs.value", true}, {"data.region.west.token", true},
		{"resource.token.web.outputs.missing", false}, {"data.region.west.missing", false},
		{"resource.token.other.outputs.value", false}, {"resource.token.web.value", false},
		{`format("%s", resource.token.web.outputs.value)`, false}, {"var.value", false},
	} {
		expr, d := hclsyntax.ParseExpression([]byte(tc.expr), "test.hcl", hcl.InitialPos)
		require.False(t, d.HasErrors(), d.Error())
		_, ok := serviceSecret(expr, index, schemas)
		require.Equal(t, tc.allowed, ok, tc.expr)
	}
	_, ok := serviceSecret(nil, index, schemas)
	require.False(t, ok)
	_, _, err := (Engine{Adapters: testAdapters()}).bindSecrets(context.Background(), config.Config{}, "receiver", Schema{}, schemas, "shop", "account.web",
		map[string]SecretRef{"password": {Provider: "service", Service: "issuer"}}, nil)
	require.Error(t, err)
}

func TestDescribeErrorPreservesSafeMetadata(t *testing.T) {
	require.Equal(t, "REQUEST_CANCELLED", DescribeError(context.Canceled).Code)
	require.Equal(t, "REQUEST_CANCELLED", DescribeError(context.DeadlineExceeded).Code)
	require.Equal(t, "CLIENT_ERROR", DescribeError(errors.New("local")).Code)
	rpc := &transport.RPCError{Code: "REVISION_CONFLICT", Category: "conflict", Retryable: true, Recommendation: "replan", Context: map[string]string{"address": "bucket.a"}}
	d := DescribeError(rpc)
	require.Equal(t, "REVISION_CONFLICT", d.Code)
	require.Equal(t, "conflict", d.Category)
	require.True(t, d.Retryable)
	require.Equal(t, "replan", d.Recommendation)
	require.Equal(t, rpc.Context, d.Context)
}
