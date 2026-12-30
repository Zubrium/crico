package config

import (
	"github.com/Zubrium/crico/cli/domain"
	"github.com/zclconf/go-cty/cty"
)

type Reader struct{}

func (Reader) Load(path string) (domain.Config, error) { return Load(path) }
func (Reader) ReadYAML(path string, dst any) error     { return ReadYAML(path, dst) }
func (Reader) Evaluate(c domain.Config, r domain.Declaration, outputs map[string]map[string]cty.Value, specs ...map[string]domain.BlockSpec) (map[string]cty.Value, error) {
	return Evaluate(c, r, outputs, specs...)
}
