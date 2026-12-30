package config

import (
	"errors"
	"github.com/hashicorp/hcl/v2"
	"github.com/zclconf/go-cty/cty"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"path/filepath"
)

type file struct {
	Projects  []Project  `hcl:"project,block"`
	Services  []Service  `hcl:"service,block"`
	Resources []Resource `hcl:"resource,block"`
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
	for _, r := range c.Resources {
		if _, ok := c.Services[r.Service]; !ok {
			return c, errors.New("unknown service")
		}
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
