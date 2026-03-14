package analyzer_test

import (
	"testing"

	"github.com/Nikitos-Naston/loglint/analyzer"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Parallel()
	settings := analyzer.DefaultSettings()
	analysistest.Run(t, analysistest.TestData(), analyzer.New(settings), "loglint")
}
