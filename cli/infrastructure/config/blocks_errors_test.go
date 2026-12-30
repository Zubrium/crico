package config

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/stretchr/testify/require"
)

func TestBlockValidation(t *testing.T) {
	specs := map[string]BlockSpec{"header": {Single: true, MinItems: 1}}
	for name, source := range map[string]string{
		"unknown":          `other {}`,
		"labels":           `header "label" {}`,
		"duplicate":        "header {}\nheader {}",
		"missing":          "",
		"dynamic label":    `dynamic {}`,
		"unknown dynamic":  `dynamic "other" {}`,
		"missing iterator": "dynamic \"header\" {\n content {}\n}",
		"bad iterator":     "dynamic \"header\" {\n for_each = []\n iterator = 1\n content {}\n}",
		"bad attribute":    "dynamic \"header\" {\n for_each = []\n extra = 1\n content {}\n}",
		"null collection":  "dynamic \"header\" {\n for_each = null\n content {}\n}",
		"unknown value":    "header { value = missing.value }",
		"nested unknown":   "header {\n other {}\n}",
	} {
		t.Run(name, func(t *testing.T) {
			f, d := hclsyntax.ParseConfig([]byte(source), "test.hcl", hcl.InitialPos)
			require.False(t, d.HasErrors(), d.Error())
			_, err := evalBlocks(f.Body.(*hclsyntax.Body).Blocks, specs, &hcl.EvalContext{})
			require.Error(t, err)
		})
	}
}
