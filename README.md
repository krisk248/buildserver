# TTS Build Server

Go-based build automation server with web UI, REST API, and multi-component project support. Replaces the legacy Bash build system.

## Features

- **Web UI** - Dashboard, project management, build history, system monitoring
- **REST API** - Full HTTP API for automation
- **Project Groups** - Multiple components per project (Angular + Maven + Gulp)
- **Build Queue** - Parallel build execution with configurable concurrency
- **Build History** - SQLite database tracking all builds
- **Rollback** - Restore previous successful builds
- **Self-Update** - Pull latest code, rebuild, and restart from CLI
- **TOML Config** - Simple, readable project configuration
- **Dark Mode** - Persistent dark/light theme toggle

## Quick Start

```bash
git clone https://github.com/krisk248/buildserver.git
cd buildserver
go build -o bin/buildserver ./cmd/buildserver
./bin/buildserver serve -c configs/dev.toml
# Open http://localhost:8080
```

## Deployment

See [DEPLOY.md](DEPLOY.md) for full Ubuntu server deployment instructions.

## CLI Commands

```bash
buildserver serve -c config.toml     # Start HTTP server
buildserver build <project>          # Build a project
buildserver build <project> --all    # Build all components
buildserver build <project> --component frontend
buildserver list                     # List all projects
buildserver validate                 # Validate all configs
buildserver migrate --from /old --to /new  # Migrate .conf to .toml
buildserver update                   # Self-update from Git
buildserver update --check           # Check for updates
buildserver version                  # Show version
```

## Project Configuration

Each project is a TOML file with `[project]` metadata and `[[components]]` array:

```toml
[project]
name = "my-app"
description = "My application"

[[components]]
name = "frontend"
type = "angular"
source_dir = "/path/to/frontend"
output_dir = "/path/to/output"
branch = "master"
auto_pull = true
npm_install = true
context = "/MyApp/"
dist_folder = "my-app"
clear_before_deploy = true

[[components]]
name = "backend"
type = "maven"
source_dir = "/path/to/backend"
output_dir = "/path/to/output"
branch = "master"
auto_pull = true
java_version = "17.0.10-tem"
skip_tests = true
clear_before_deploy = true
```

### Build Types

| Type      | Use Case      | Key Options                                      |
| --------- | ------------- | ------------------------------------------------ |
| `angular` | Angular apps  | context, dist_folder, npm_install                |
| `gulp`    | Gulp projects | dist_folder, npm_install                         |
| `maven`   | Java/Spring   | java_version, war_file, exploded_dir, props_file |
| `custom`  | Shell scripts | command (any shell command)                      |

## API Endpoints

| Method | Path                       | Description         |
| ------ | -------------------------- | ------------------- |
| GET    | /api/health                | Health check        |
| GET    | /api/projects              | List all projects   |
| GET    | /api/projects/{name}       | Get project details |
| POST   | /api/projects/{name}/build | Trigger build       |
| GET    | /api/builds                | List builds         |
| GET    | /api/builds/{id}           | Get build details   |
| GET    | /api/builds/{id}/logs      | Get build logs      |
| POST   | /api/builds/{id}/cancel    | Cancel build        |
| POST   | /api/builds/{id}/rollback  | Rollback build      |
| GET    | /api/config                | Get server config   |

## Tech Stack

- **Go 1.23+** - Single binary, no runtime dependencies
- **chi** - HTTP router
- **htmx** - Live UI updates via polling
- **Tailwind CSS** - Styling (CDN)
- **SQLite** - Build history (pure Go, no CGO)
- **TOML** - Configuration format
- **cobra** - CLI framework

## Directory Layout

```
cmd/buildserver/          # CLI entry point
internal/
  api/                    # REST API handlers
  builder/                # Build executors (angular, gulp, maven, custom)
  config/                 # TOML config loading
  git/                    # Git operations
  java/                   # SDKMAN integration
  logging/                # Structured logging
  migrate/                # Legacy .conf migration
  queue/                  # Build queue
  store/                  # SQLite database
  system/                 # System info (disk, uptime)
  updater/                # Self-update logic
  web/                    # Web UI handlers
web/
  templates/              # HTML templates
  static/                 # CSS/JS assets
configs/                  # Example configs
scripts/                  # systemd service, install script
```
