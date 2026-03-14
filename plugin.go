package loglint

import (
	"fmt"

	"github.com/Nikitos-Naston/loglint/analyzer"
	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

const Name = "loglint"

func init() {
	register.Plugin(Name, New)
}

type Plugin struct {
	settings analyzer.Settings
}

func New(raw any) (register.LinterPlugin, error) {
	settings, err := analyzer.DecodeSettings(raw)
	if err != nil {
		return nil, fmt.Errorf("decode settings: %w", err)
	}

	return &Plugin{settings: settings}, nil
}

func (p *Plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{analyzer.New(p.settings)}, nil
}

func (p *Plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}
