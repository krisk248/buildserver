package builder

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"buildserver/internal/config"
	"buildserver/internal/git"
)

type GulpBuilder struct{}

func (b *GulpBuilder) Type() string {
	return "gulp"
}

func (b *GulpBuilder) Build(ctx context.Context, component *config.Component, logger *slog.Logger) error {
	logger.Info("starting gulp build", "component", component.Name)

	if component.AutoPull {
		logger.Info("pulling latest changes")
		if err := git.Pull(component.SourceDir); err != nil {
			return fmt.Errorf("git pull failed: %w", err)
		}
	}

	if component.Branch != "" {
		logger.Info("checking out branch", "branch", component.Branch)
		if err := git.Checkout(component.SourceDir, component.Branch); err != nil {
			return fmt.Errorf("git checkout failed: %w", err)
		}
	}

	if component.NPMInstall {
		logger.Info("running npm install")
		if err := RunCommand(ctx, component.SourceDir, nil, logger, "npm", "install"); err != nil {
			return fmt.Errorf("npm install failed: %w", err)
		}
	}

	logger.Info("running gulp nomu")
	if err := RunCommand(ctx, component.SourceDir, nil, logger, "gulp", "nomu"); err != nil {
		return fmt.Errorf("gulp build failed: %w", err)
	}

	distPath := filepath.Join(component.SourceDir, "dist", component.DistFolder)
	logger.Info("dist path", "path", distPath)

	if _, err := os.Stat(distPath); err != nil {
		return fmt.Errorf("dist folder not found at %s: %w", distPath, err)
	}

	if component.ClearBeforeDeploy {
		logger.Info("clearing output directory", "dir", component.OutputDir)
		if err := os.RemoveAll(component.OutputDir); err != nil {
			return fmt.Errorf("failed to clear output directory: %w", err)
		}
	}

	if err := os.MkdirAll(component.OutputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	logger.Info("copying build artifacts to output", "from", distPath, "to", component.OutputDir)
	if err := copyDir(distPath, component.OutputDir); err != nil {
		return fmt.Errorf("failed to copy build artifacts: %w", err)
	}

	logger.Info("gulp build completed successfully")
	return nil
}
