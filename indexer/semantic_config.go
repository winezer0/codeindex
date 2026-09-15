package indexer

import (
	"github.com/winezer0/semantic/semmgr"
	"github.com/winezer0/semantic/semtypes"
)

// semanticConfigFor maps IndexConfig provider flags before provider registration.
func semanticConfigFor(cfg IndexConfig) semtypes.Config {
	config := semmgr.DefaultConfig()
	if !cfg.EnableTSTypes {
		config.TSTypes = nil
	}
	if !cfg.EnableGoAnalysis {
		config.GoAnalysis = nil
	} else {
		for i := range config.GoAnalysis {
			config.GoAnalysis[i].IncludeTests = !cfg.ExcludeTests
		}
	}
	if !cfg.EnableLSP {
		config.LSP = nil
	}
	if !cfg.EnableSCIP {
		config.SCIP = nil
	}
	return config
}
