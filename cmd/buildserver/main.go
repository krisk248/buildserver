package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"buildserver/internal/api"
	"buildserver/internal/builder"
	"buildserver/internal/config"
	"buildserver/internal/logging"
	"buildserver/internal/migrate"
	"buildserver/internal/queue"
	"buildserver/internal/store"
	"buildserver/internal/updater"
	"buildserver/internal/web"

	"github.com/fatih/color"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/sahilm/fuzzy"
	"github.com/spf13/cobra"
)

var (
	version    = "dev"
	configFile string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "buildserver",
		Short: "TTS Build Server - Automated build system for Angular, Gulp, and Maven projects",
		Long:  "A Go-based build automation server replacing the legacy Bash build system.",
	}

	rootCmd.PersistentFlags().StringVarP(&configFile, "config", "c", "/etc/buildserver/config.toml", "path to server config file")

	rootCmd.AddCommand(buildCmd())
	rootCmd.AddCommand(listCmd())
	rootCmd.AddCommand(versionCmd())
	rootCmd.AddCommand(validateCmd())
	rootCmd.AddCommand(migrateCmd())
	rootCmd.AddCommand(serveCmd())
	rootCmd.AddCommand(updateCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func buildCmd() *cobra.Command {
	var componentName string
	var buildAll bool

	cmd := &cobra.Command{
		Use:   "build <project-name>",
		Short: "Build a project or component",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			projectName := args[0]

			cfg, err := config.LoadServerConfig(configFile)
			if err != nil {
				return fmt.Errorf("failed to load server config: %w", err)
			}

			logger, err := logging.SetupLogger(cfg.Server.LogLevel, cfg.Paths.LogDir)
			if err != nil {
				return fmt.Errorf("failed to setup logger: %w", err)
			}

			projects, err := config.LoadAllProjects(cfg.Paths.ProjectsDir)
			if err != nil {
				return fmt.Errorf("failed to load projects: %w", err)
			}

			if len(projects) == 0 {
				return fmt.Errorf("no projects found in %s", cfg.Paths.ProjectsDir)
			}

			group, err := findProjectGroup(projectName, projects)
			if err != nil {
				return err
			}

			var componentsToBuild []config.Component
			if buildAll {
				componentsToBuild = group.Components
			} else if componentName != "" {
				for _, comp := range group.Components {
					if comp.Name == componentName {
						componentsToBuild = append(componentsToBuild, comp)
						break
					}
				}
				if len(componentsToBuild) == 0 {
					return fmt.Errorf("component %s not found in project %s", componentName, group.Project.Name)
				}
			} else {
				if len(group.Components) == 1 {
					componentsToBuild = group.Components
				} else {
					logging.PrintInfo(fmt.Sprintf("Project %s has multiple components:", group.Project.Name))
					for i, comp := range group.Components {
						fmt.Printf("  %d. %s (%s)\n", i+1, comp.Name, comp.Type)
					}
					return fmt.Errorf("please specify a component with --component or use --all")
				}
			}

			for _, component := range componentsToBuild {
				logging.PrintHeader(fmt.Sprintf("Building: %s / %s", group.Project.Name, component.Name))
				logging.PrintInfo(fmt.Sprintf("Type: %s", component.Type))
				logging.PrintInfo(fmt.Sprintf("Source: %s", component.SourceDir))
				logging.PrintInfo(fmt.Sprintf("Output: %s", component.OutputDir))

				buildLogger, err := logging.SetupBuildLogger(cfg.Paths.LogDir, group.Project.Name+"_"+component.Name)
				if err != nil {
					return fmt.Errorf("failed to setup build logger: %w", err)
				}

				b, err := builder.Get(component.Type)
				if err != nil {
					buildLogger.Close()
					return fmt.Errorf("failed to get builder: %w", err)
				}

				ctx, cancel := context.WithTimeout(context.Background(), cfg.GetBuildTimeout())

				start := time.Now()

				if err := b.Build(ctx, &component, buildLogger.Logger); err != nil {
					cancel()
					buildLogger.Close()
					logging.PrintError(fmt.Sprintf("Build failed: %v", err))
					if component.OnFailure != "" {
						logger.Info("running on_failure hook", "command", component.OnFailure)
					}
					return err
				}

				cancel()
				buildLogger.Close()

				duration := time.Since(start)
				logging.PrintSuccess(fmt.Sprintf("Build completed in %s", duration.Round(time.Second)))

				if component.PostBuild != "" {
					logger.Info("running post_build hook", "command", component.PostBuild)
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&componentName, "component", "", "component to build")
	cmd.Flags().BoolVar(&buildAll, "all", false, "build all components")

	return cmd
}

func listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all projects and components",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadServerConfig(configFile)
			if err != nil {
				return fmt.Errorf("failed to load server config: %w", err)
			}

			projects, err := config.LoadAllProjects(cfg.Paths.ProjectsDir)
			if err != nil {
				return fmt.Errorf("failed to load projects: %w", err)
			}

			if len(projects) == 0 {
				logging.PrintWarning("No projects found")
				return nil
			}

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
			fmt.Fprintln(w, color.CyanString("PROJECT\tCOMPONENTS\tTYPES"))

			for _, group := range projects {
				typeMap := make(map[string]bool)
				for _, comp := range group.Components {
					typeMap[comp.Type] = true
				}
				types := []string{}
				for t := range typeMap {
					types = append(types, t)
				}
				fmt.Fprintf(w, "%s\t%d\t%s\n", group.Project.Name, len(group.Components), strings.Join(types, ", "))
			}

			w.Flush()
			return nil
		},
	}
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("buildserver version %s\n", version)
		},
	}
}

func validateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validate all configuration files",
		RunE: func(cmd *cobra.Command, args []string) error {
			logging.PrintHeader("Validating Configuration")

			logging.PrintInfo("Validating server config...")
			cfg, err := config.LoadServerConfig(configFile)
			if err != nil {
				logging.PrintError(fmt.Sprintf("Server config invalid: %v", err))
				return err
			}
			logging.PrintSuccess("Server config valid")

			logging.PrintInfo(fmt.Sprintf("Loading projects from %s...", cfg.Paths.ProjectsDir))
			projects, err := config.LoadAllProjects(cfg.Paths.ProjectsDir)
			if err != nil {
				logging.PrintError(fmt.Sprintf("Failed to load projects: %v", err))
				return err
			}

			if len(projects) == 0 {
				logging.PrintWarning("No projects found")
				return nil
			}

			logging.PrintSuccess(fmt.Sprintf("Loaded %d projects", len(projects)))

			for name, proj := range projects {
				if err := proj.Validate(); err != nil {
					logging.PrintError(fmt.Sprintf("%s: %v", name, err))
				} else {
					logging.PrintSuccess(fmt.Sprintf("%s: valid", name))
				}
			}

			return nil
		},
	}
}

func migrateCmd() *cobra.Command {
	var fromDir, toDir string

	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Migrate .conf files to .toml format",
		RunE: func(cmd *cobra.Command, args []string) error {
			if fromDir == "" || toDir == "" {
				return fmt.Errorf("both --from and --to flags are required")
			}

			logging.PrintHeader("Migrating Configuration Files")
			logging.PrintInfo(fmt.Sprintf("Source: %s", fromDir))
			logging.PrintInfo(fmt.Sprintf("Destination: %s", toDir))

			count, err := migrate.MigrateDirectory(fromDir, toDir)
			if err != nil {
				logging.PrintError(fmt.Sprintf("Migration failed: %v", err))
				return err
			}

			logging.PrintSuccess(fmt.Sprintf("Migrated %d files successfully", count))
			return nil
		},
	}

	cmd.Flags().StringVar(&fromDir, "from", "", "source directory containing .conf files")
	cmd.Flags().StringVar(&toDir, "to", "", "destination directory for .toml files")
	cmd.MarkFlagRequired("from")
	cmd.MarkFlagRequired("to")

	return cmd
}

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start HTTP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadServerConfig(configFile)
			if err != nil {
				return fmt.Errorf("failed to load server config: %w", err)
			}

			logger, err := logging.SetupLogger(cfg.Server.LogLevel, cfg.Paths.LogDir)
			if err != nil {
				return fmt.Errorf("failed to setup logger: %w", err)
			}

			projects, err := config.LoadAllProjects(cfg.Paths.ProjectsDir)
			if err != nil {
				return fmt.Errorf("failed to load projects: %w", err)
			}

			if len(projects) == 0 {
				logging.PrintWarning("No projects found")
			} else {
				logging.PrintInfo(fmt.Sprintf("Loaded %d projects", len(projects)))
			}

			if err := os.MkdirAll(cfg.Server.DataDir, 0755); err != nil {
				return fmt.Errorf("failed to create data directory: %w", err)
			}

			dbPath := filepath.Join(cfg.Server.DataDir, "buildserver.db")
			db, err := store.Open(dbPath)
			if err != nil {
				return fmt.Errorf("failed to open database: %w", err)
			}
			defer db.Close()

			if cfg.Auth.Enabled && cfg.Auth.APIKey == "" {
				cfg.Auth.APIKey = uuid.New().String()
				logging.PrintInfo(fmt.Sprintf("Generated API Key: %s", cfg.Auth.APIKey))
				logging.PrintWarning("Save this API key in your config file")
			}

			buildQueue := queue.New(cfg.Server.MaxParallelBuilds, db, projects, cfg)
			defer buildQueue.Shutdown()

			r := chi.NewRouter()

			apiRouter := api.NewRouter(buildQueue, db, projects, cfg)
			r.Mount("/api", apiRouter)

			webHandler, err := web.NewHandler(buildQueue, db, projects, cfg, configFile)
			if err != nil {
				return fmt.Errorf("failed to create web handler: %w", err)
			}

			r.Get("/", webHandler.Dashboard)
			r.Get("/projects", webHandler.Projects)
			r.Get("/projects/{name}", webHandler.ProjectDetail)
			r.Post("/projects/{name}/build", webHandler.TriggerBuild)
			r.Get("/builds/{id}", webHandler.BuildDetail)
			r.Post("/builds/{id}/cancel", webHandler.CancelBuild)
			r.Post("/builds/{id}/rollback", webHandler.RollbackBuild)
			r.Get("/settings", webHandler.Settings)
			r.Post("/settings/save", webHandler.SaveSettings)
			r.Get("/security", webHandler.Security)
			r.Get("/analytics", webHandler.Analytics)
			r.Get("/system", webHandler.System)

			r.Get("/partials/builds/recent", webHandler.PartialRecentBuilds)
			r.Get("/partials/builds/{id}/log", webHandler.PartialBuildLog)
			r.Get("/partials/builds/{id}/status", webHandler.PartialBuildStatus)

			addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
			server := &http.Server{
				Addr:         addr,
				Handler:      r,
				ReadTimeout:  30 * time.Second,
				WriteTimeout: 30 * time.Second,
				IdleTimeout:  60 * time.Second,
			}

			go func() {
				logging.PrintHeader(fmt.Sprintf("Build Server Started"))
				logging.PrintSuccess(fmt.Sprintf("Server listening on http://%s", addr))
				logging.PrintInfo(fmt.Sprintf("Max parallel builds: %d", cfg.Server.MaxParallelBuilds))
				if cfg.Auth.Enabled {
					logging.PrintInfo("API authentication enabled")
				}

				if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					logger.Error("server failed", "error", err)
					os.Exit(1)
				}
			}()

			sigChan := make(chan os.Signal, 1)
			signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
			<-sigChan

			logging.PrintInfo("Shutting down gracefully...")

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			if err := server.Shutdown(ctx); err != nil {
				return fmt.Errorf("server shutdown failed: %w", err)
			}

			logging.PrintSuccess("Server stopped")
			return nil
		},
	}
}

func updateCmd() *cobra.Command {
	var checkOnly bool

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update build server from Git source",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadServerConfig(configFile)
			if err != nil {
				return fmt.Errorf("failed to load server config: %w", err)
			}

			if cfg.Update.SourceDir == "" {
				return fmt.Errorf("update.source_dir is not set in config")
			}

			u := updater.New(cfg.Update.SourceDir, cfg.Update.BinaryPath, cfg.Update.ServiceName)

			if checkOnly {
				hasUpdates, currentCommit, latestCommit, err := u.CheckForUpdates()
				if err != nil {
					logging.PrintError(fmt.Sprintf("Failed to check for updates: %v", err))
					return err
				}

				logging.PrintHeader("Update Status")
				logging.PrintInfo(fmt.Sprintf("Current commit: %s", currentCommit[:8]))
				logging.PrintInfo(fmt.Sprintf("Latest commit:  %s", latestCommit[:8]))

				if hasUpdates {
					logging.PrintWarning("Updates available")
				} else {
					logging.PrintSuccess("Build server is up to date")
				}

				return nil
			}

			if err := u.Update(); err != nil {
				logging.PrintError(fmt.Sprintf("Update failed: %v", err))
				return err
			}

			logging.PrintSuccess("Build server updated successfully")
			return nil
		},
	}

	cmd.Flags().BoolVar(&checkOnly, "check", false, "check for updates without applying")

	return cmd
}

func findProjectGroup(name string, projects map[string]*config.ProjectGroup) (*config.ProjectGroup, error) {
	if group, ok := projects[name]; ok {
		return group, nil
	}

	projectNames := make([]string, 0, len(projects))
	for name := range projects {
		projectNames = append(projectNames, name)
	}

	matches := fuzzy.Find(name, projectNames)

	if len(matches) == 0 {
		return nil, fmt.Errorf("no project found matching '%s'", name)
	}

	if len(matches) == 1 {
		return projects[matches[0].Str], nil
	}

	var exactMatch *config.ProjectGroup
	for _, match := range matches {
		if strings.EqualFold(match.Str, name) {
			exactMatch = projects[match.Str]
			break
		}
	}

	if exactMatch != nil {
		return exactMatch, nil
	}

	if len(matches) > 5 {
		matches = matches[:5]
	}

	fmt.Println("Multiple matches found:")
	for i, match := range matches {
		fmt.Printf("  %d. %s\n", i+1, match.Str)
	}

	return nil, fmt.Errorf("project name '%s' is ambiguous", name)
}
