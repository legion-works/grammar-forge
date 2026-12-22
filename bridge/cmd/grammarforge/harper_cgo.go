//go:build cgo

package main

import (
	"log/slog"

	"github.com/grammarforge/bridge/internal/config"
	"github.com/grammarforge/bridge/internal/harperffi"
)

func buildHarper(cfg config.Config) *harperffi.Harper {
	harper := harperffi.NewWithOptions(harperffi.Options{
		Markdown:        cfg.HarperMarkdown,
		IgnoreLinkTitle: cfg.HarperIgnoreLinkTitle,
		Dialect:         harperffi.DialectCode(cfg.HarperDialect),
		DisabledRules:   cfg.HarperDisabledRules,
		EnabledRules:    cfg.HarperEnabledRules,
		MaxInputLen:     cfg.HarperMaxInputLen,
		UserDictPath:    cfg.HarperUserDictPath,
		IndexWords:      cfg.FastPathSkipUnfinishedWord,
	})
	// Log the warning here because `config` supplies the environment names and the adapter supplies only the keys.
	unknown := harper.UnknownRuleOverrides()
	for _, rule := range unknown.DisabledRules {
		slog.Warn("unknown Harper rule override", "setting", config.EnvHarperDisabledRules, "rule", rule)
	}
	for _, rule := range unknown.EnabledRules {
		slog.Warn("unknown Harper rule override", "setting", config.EnvHarperEnabledRules, "rule", rule)
	}
	return harper
}
