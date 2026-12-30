package domain

import (
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
)

type Connection struct {
	Timeout            string `yaml:"timeout"`
	Socket             string `yaml:"socket"`
	URL                string `yaml:"url"`
	TokenEnv           string `yaml:"token_env"`
	RecipientServiceID string `yaml:"recipient_service_id"`
	CAFile             string `yaml:"ca_file"`
	CredentialAddress  string `yaml:"credential_address"`
	BasicUserEnv       string `yaml:"basic_user_env"`
	BasicPasswordEnv   string `yaml:"basic_password_env"`
	APIKeyEnv          string `yaml:"api_key_env"`
	APIKeyHeader       string `yaml:"api_key_header"`
	ClientCertFile     string `yaml:"client_cert_file"`
	ClientKeyFile      string `yaml:"client_key_file"`
	AuthProvider       string `yaml:"auth_provider"`
	CredentialID       string `yaml:"credential_id"`
}
type Settings struct {
	ModuleDirs         []string              `yaml:"module_dirs"`
	Services           map[string]Connection `yaml:"services"`
	SensitiveTransfers []SensitiveTransfer   `yaml:"sensitive_transfers"`
}
type SensitiveTransfer struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}
type Entry struct {
	Name string `yaml:"name" json:"name"`
	ID   string `yaml:"service_id" json:"service_id"`
}
type Manifest struct {
	Version  string  `yaml:"format_version" json:"format_version"`
	Project  string  `yaml:"project_id" json:"project_id"`
	Services []Entry `yaml:"services" json:"services"`
}
type Project struct {
	ID string `hcl:"id,label"`
}
type Service struct {
	Name       string     `hcl:"name,label"`
	Version    string     `hcl:"schema_version"`
	Connection Connection `hcl:"-"`
}
type Declaration struct {
	Source           hcl.Range
	DependencyRanges map[string]hcl.Range
	Action           bool
	Data             bool
	InstanceKind     string
	InstanceKey      cty.Value
	InstanceValue    cty.Value
	Suffix           string
	Count, ForEach   hcl.Expression
	Type             string               `hcl:"type,label"`
	Name             string               `hcl:"name,label"`
	Service          string               `hcl:"service"`
	Values           map[string]cty.Value `hcl:",remain"`
	Lifecycle        Lifecycle
	Dependencies     []string
	Expressions      map[string]hcl.Expression
	Blocks           []*hclsyntax.Block
}

func (r Declaration) Address() string {
	if r.Data {
		return "data." + r.Type + "." + r.Name + r.Suffix
	}
	if r.Action {
		return "action." + r.Type + "." + r.Name + r.Suffix
	}
	return r.Type + "." + r.Name + r.Suffix
}

type Lifecycle struct {
	PreventDestroy      *bool
	CreateBeforeDestroy bool
	IgnoreChanges       []string
}
type Policy struct {
	Name                            string
	PreventDestroy, RequireApproval bool
	MaxDeletions                    *int
}
type Move struct{ From, To string }
type Config struct {
	Project     string
	Services    map[string]Service
	Resources   []Declaration
	Settings    Settings
	Policies    []Policy
	Moves       []Move
	Variables   map[string]cty.Value
	Locals      map[string]hcl.Expression
	Collections map[string]Declaration
	Functions   map[string]function.Function
}

type BlockSpec struct {
	Single             bool
	MinItems, MaxItems int
	Blocks             map[string]BlockSpec
}

// FileSource and SecretReference identify inputs without resolving their contents.
type FileSource struct{ Path string }
type SecretReference struct{ Provider, ID string }
