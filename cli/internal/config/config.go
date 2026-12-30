package config

import (
	"errors"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"path/filepath"
)

type Connection struct {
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
type Resource struct {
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

func (r Resource) Address() string {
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
type file struct {
	Projects  []Project  `hcl:"project,block"`
	Services  []Service  `hcl:"service,block"`
	Resources []Resource `hcl:"resource,block"`
}
type Config struct {
	Project     string
	Services    map[string]Service
	Resources   []Resource
	Settings    Settings
	Policies    []Policy
	Moves       []Move
	Variables   map[string]cty.Value
	Locals      map[string]hcl.Expression
	Collections map[string]Resource
	Functions   map[string]function.Function
}

func ReadYAML(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("invalid YAML: " + filepath.Base(path))
	}
	return nil
}
func Load(dir string) (Config, error) {
	c := Config{Services: map[string]Service{}, Variables: map[string]cty.Value{}, Locals: map[string]hcl.Expression{}, Collections: map[string]Resource{}}
	if err := ReadYAML(filepath.Join(dir, "crico.yaml"), &c.Settings); err != nil {
		return c, err
	}
	seen := map[string]bool{}
	sources, err := expandModules(dir, c.Settings.ModuleDirs)
	if err != nil {
		return c, err
	}
	for _, source := range sources {
		if err := parseSource(source.path, source.data, &c, seen); err != nil {
			return c, err
		}
	}
	if c.Project == "" {
		return c, errors.New("missing project or service")
	}
	if err := expandInstances(&c); err != nil {
		return c, err
	}
	seen = map[string]bool{}
	for _, r := range c.Resources {
		if seen[r.Address()] {
			return c, errors.New("duplicate instance")
		}
		seen[r.Address()] = true
	}
	for _, r := range c.Resources {
		if _, ok := c.Services[r.Service]; !ok {
			return c, errors.New("unknown service")
		}
	}
	from, to := map[string]bool{}, map[string]bool{}
	for _, m := range c.Moves {
		if from[m.From] || to[m.To] || !seen[m.To] || seen[m.From] {
			return c, errors.New("ambiguous moved declaration")
		}
		from[m.From] = true
		to[m.To] = true
	}
	if err := expandDependencies(&c, seen); err != nil {
		return c, err
	}
	return c, nil
}
