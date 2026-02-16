package builder

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"buildserver/internal/config"
	"buildserver/internal/git"
	"buildserver/internal/java"
)

type MavenBuilder struct{}

func (b *MavenBuilder) Type() string {
	return "maven"
}

func (b *MavenBuilder) Build(ctx context.Context, component *config.Component, logger *slog.Logger) error {
	logger.Info("starting maven build", "component", component.Name)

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

	logger.Info("setting java version", "version", component.JavaVersion)
	env, err := java.SetJavaVersion(component.JavaVersion)
	if err != nil {
		return fmt.Errorf("failed to set java version: %w", err)
	}

	logger.Info("java home", "path", env["JAVA_HOME"])

	args := []string{"clean", "install"}
	if component.SkipTests {
		args = append(args, "-DskipTests")
	}
	if component.ExtraArgs != "" {
		args = append(args, component.ExtraArgs)
	}

	logger.Info("running mvn clean install", "args", args)
	if err := RunCommand(ctx, component.SourceDir, env, logger, "mvn", args...); err != nil {
		return fmt.Errorf("maven build failed: %w", err)
	}

	if component.WarFile != "" {
		logger.Info("deploying war file", "file", component.WarFile)
		if err := b.deployWarFile(component, logger); err != nil {
			return fmt.Errorf("failed to deploy war file: %w", err)
		}
	}

	if component.ExplodedDir != "" {
		logger.Info("deploying exploded directory", "dir", component.ExplodedDir)
		if err := b.deployExplodedDir(component, logger); err != nil {
			return fmt.Errorf("failed to deploy exploded directory: %w", err)
		}
	}

	logger.Info("maven build completed successfully")
	return nil
}

func (b *MavenBuilder) deployWarFile(component *config.Component, logger *slog.Logger) error {
	warPath := filepath.Join(component.SourceDir, "target", component.WarFile)
	if _, err := os.Stat(warPath); err != nil {
		return fmt.Errorf("war file not found at %s: %w", warPath, err)
	}

	if err := os.MkdirAll(component.OutputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	destPath := filepath.Join(component.OutputDir, component.WarFile)
	logger.Info("copying war file", "from", warPath, "to", destPath)

	if err := copyFile(warPath, destPath); err != nil {
		return fmt.Errorf("failed to copy war file: %w", err)
	}

	return nil
}

func (b *MavenBuilder) deployExplodedDir(component *config.Component, logger *slog.Logger) error {
	explodedPath := filepath.Join(component.SourceDir, "target", component.ExplodedDir)
	if _, err := os.Stat(explodedPath); err != nil {
		return fmt.Errorf("exploded directory not found at %s: %w", explodedPath, err)
	}

	if component.PropsFile != "" {
		logger.Info("copying properties file", "file", component.PropsFile)
		destPropsPath := filepath.Join(explodedPath, "WEB-INF", "classes", "application.properties")

		if err := os.MkdirAll(filepath.Dir(destPropsPath), 0755); err != nil {
			return fmt.Errorf("failed to create properties directory: %w", err)
		}

		if err := copyFile(component.PropsFile, destPropsPath); err != nil {
			return fmt.Errorf("failed to copy properties file: %w", err)
		}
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

	logger.Info("copying exploded directory to output", "from", explodedPath, "to", component.OutputDir)
	if err := copyDir(explodedPath, component.OutputDir); err != nil {
		return fmt.Errorf("failed to copy exploded directory: %w", err)
	}

	return nil
}
