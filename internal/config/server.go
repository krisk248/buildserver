package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type ServerConfig struct {
	Server   ServerSettings      `toml:"server"`
	Paths    PathSettings        `toml:"paths"`
	Git      GitSettings         `toml:"git"`
	Auth     AuthSettings        `toml:"auth"`
	Groups   map[string][]string `toml:"groups"`
	Rollback RollbackSettings    `toml:"rollback"`
	Update   UpdateSettings      `toml:"update"`
}

type ServerSettings struct {
	Host              string `toml:"host"`
	Port              int    `toml:"port"`
	DataDir           string `toml:"data_dir"`
	LogLevel          string `toml:"log_level"`
	MaxParallelBuilds int    `toml:"max_parallel_builds"`
	BuildTimeout      string `toml:"build_timeout"`
}

type PathSettings struct {
	SourceRoot  string `toml:"source_root"`
	OutputRoot  string `toml:"output_root"`
	ProjectsDir string `toml:"projects_dir"`
	LogDir      string `toml:"log_dir"`
}

type GitSettings struct {
	DefaultPull      bool `toml:"default_pull"`
	FetchBeforeBuild bool `toml:"fetch_before_build"`
}

type AuthSettings struct {
	Enabled bool   `toml:"enabled"`
	APIKey  string `toml:"api_key"`
}

type RollbackSettings struct {
	KeepLast     int    `toml:"keep_last"`
	ArtifactsDir string `toml:"artifacts_dir"`
}

type UpdateSettings struct {
	SourceDir   string `toml:"source_dir"`
	BinaryPath  string `toml:"binary_path"`
	ServiceName string `toml:"service_name"`
}

func LoadServerConfig(path string) (*ServerConfig, error) {
	if path == "" {
		path = "/etc/buildserver/config.toml"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read server config: %w", err)
	}

	var cfg ServerConfig
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse server config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid server config: %w", err)
	}

	return &cfg, nil
}

func (c *ServerConfig) Validate() error {
	if c.Server.Host == "" {
		c.Server.Host = "0.0.0.0"
	}

	if c.Server.Port <= 0 {
		c.Server.Port = 8080
	}

	if c.Server.DataDir == "" {
		c.Server.DataDir = "/var/lib/buildserver"
	}

	if c.Server.LogLevel == "" {
		c.Server.LogLevel = "info"
	}

	if c.Server.MaxParallelBuilds <= 0 {
		c.Server.MaxParallelBuilds = 2
	}

	if c.Server.BuildTimeout == "" {
		c.Server.BuildTimeout = "30m"
	}

	if _, err := time.ParseDuration(c.Server.BuildTimeout); err != nil {
		return fmt.Errorf("invalid build_timeout: %w", err)
	}

	if c.Paths.ProjectsDir == "" {
		return fmt.Errorf("paths.projects_dir is required")
	}

	if c.Paths.LogDir == "" {
		c.Paths.LogDir = "/var/log/buildserver"
	}

	if c.Rollback.ArtifactsDir == "" {
		c.Rollback.ArtifactsDir = filepath.Join(c.Server.DataDir, "artifacts")
	}

	if c.Update.BinaryPath == "" {
		execPath, err := os.Executable()
		if err == nil {
			c.Update.BinaryPath = execPath
		}
	}

	if c.Update.ServiceName == "" {
		c.Update.ServiceName = "buildserver"
	}

	return nil
}

func (c *ServerConfig) GetBuildTimeout() time.Duration {
	timeout, _ := time.ParseDuration(c.Server.BuildTimeout)
	return timeout
}

func (c *ServerConfig) SaveToFile(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create config file: %w", err)
	}
	defer file.Close()

	encoder := toml.NewEncoder(file)
	if err := encoder.Encode(c); err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	return nil
}
