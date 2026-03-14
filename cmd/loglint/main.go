package main

import (
	"github.com/Nikitos-Naston/loglint/analyzer"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(analyzer.New(analyzer.DefaultSettings()))
}
