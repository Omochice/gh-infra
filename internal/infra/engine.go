package infra

import (
	"github.com/babarot/gh-infra/internal/fileset"
	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/repository"
	"github.com/babarot/gh-infra/internal/ui"
)

// engine holds the runtime context shared between Plan and Apply.
type engine struct {
	repo    *repository.Processor
	file    *fileset.Processor
	printer ui.Printer
}

func newEngine(runner glab.Runner, printer ui.Printer) *engine {
	return &engine{
		repo:    repository.NewProcessor(runner),
		file:    fileset.NewProcessor(runner, printer),
		printer: printer,
	}
}
