package builder

import (
	"context"
	"log/slog"
	"os"

	"buildserver/internal/config"
	"buildserver/internal/git"
)

type CustomBuilder struct{}

func (b *CustomBuilder) Type() string {
	return "custom"
}

func (b *CustomBuilder) Build(ctx context.Context, component *config.Component, logger *slog.Logger) error {
	logger.Info("starting custom build", "component", component.Name)

	if component.AutoPull && component.SourceDir != "" {
		logger.Info("pulling latest changes")
		if err := git.Pull(component.SourceDir); err != nil {
			logger.Warn("git pull failed", "error", err)
		}
	}

	if component.Branch != "" && component.SourceDir != "" {
		logger.Info("checking out branch", "branch", component.Branch)
		if err := git.Checkout(component.SourceDir, component.Branch); err != nil {
			logger.Warn("git checkout failed", "error", err)
		}
	}

	workDir := component.SourceDir
	if workDir == "" {
		workDir, _ = os.Getwd()
	}

	logger.Info("running custom command", "command", component.Command, "dir", workDir)
	if err := RunCommand(ctx, workDir, nil, logger, "sh", "-c", component.Command); err != nil {
		return err
	}

	logger.Info("custom build completed successfully")
	return nil
}
