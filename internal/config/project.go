package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type ProjectGroup struct {
	Project    ProjectMeta `toml:"project"`
	Components []Component `toml:"components"`

	ConfigPath string `toml:"-"`
}

type ProjectMeta struct {
	Name        string   `toml:"name"`
	Description string   `toml:"description"`
	Tags        []string `toml:"tags"`
}

type Component struct {
	Name      string `toml:"name"`
	Type      string `toml:"type"`
	SourceDir string `toml:"source_dir"`
	OutputDir string `toml:"output_dir"`
	Branch    string `toml:"branch"`
	AutoPull  bool   `toml:"auto_pull"`

	// Angular/Gulp specific
	NPMInstall bool   `toml:"npm_install"`
	Context    string `toml:"context"`
	DistFolder string `toml:"dist_folder"`

	// Maven specific
	JavaVersion string `toml:"java_version"`
	WarFile     string `toml:"war_file"`
	ExplodedDir string `toml:"exploded_dir"`
	PropsFile   string `toml:"props_file"`
	SkipTests   bool   `toml:"skip_tests"`
	ExtraArgs   string `toml:"extra_args"`

	// Custom specific
	Command string `toml:"command"`

	// Common
	ClearBeforeDeploy bool `toml:"clear_before_deploy"`

	// Hooks
	PreBuild  string `toml:"pre_build"`
	PostBuild string `toml:"post_build"`
	OnFailure string `toml:"on_failure"`
}

func LoadProjectGroup(path string) (*ProjectGroup, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read project config: %w", err)
	}

	var group ProjectGroup
	if err := toml.Unmarshal(data, &group); err != nil {
		return nil, fmt.Errorf("failed to parse project config: %w", err)
	}

	group.ConfigPath = path

	if err := group.Validate(); err != nil {
		return nil, fmt.Errorf("invalid project config: %w", err)
	}

	return &group, nil
}

func LoadAllProjects(projectsDir string) (map[string]*ProjectGroup, error) {
	projects := make(map[string]*ProjectGroup)

	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read projects directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			continue
		}

		path := filepath.Join(projectsDir, entry.Name())
		group, err := LoadProjectGroup(path)
		if err != nil {
			return nil, fmt.Errorf("failed to load project %s: %w", entry.Name(), err)
		}

		projects[group.Project.Name] = group
	}

	return projects, nil
}

func (pg *ProjectGroup) Validate() error {
	if pg.Project.Name == "" {
		return fmt.Errorf("project.name is required")
	}

	if len(pg.Components) == 0 {
		return fmt.Errorf("at least one component is required")
	}

	componentNames := make(map[string]bool)
	for i, comp := range pg.Components {
		if err := comp.Validate(); err != nil {
			return fmt.Errorf("component %d (%s): %w", i, comp.Name, err)
		}

		if componentNames[comp.Name] {
			return fmt.Errorf("duplicate component name: %s", comp.Name)
		}
		componentNames[comp.Name] = true
	}

	return nil
}

func (c *Component) Validate() error {
	if c.Name == "" {
		return fmt.Errorf("name is required")
	}

	if c.Type == "" {
		return fmt.Errorf("type is required")
	}

	validTypes := map[string]bool{
		"angular": true,
		"gulp":    true,
		"maven":   true,
		"custom":  true,
	}

	if !validTypes[c.Type] {
		return fmt.Errorf("type must be angular, gulp, maven, or custom")
	}

	if c.Type == "custom" {
		if c.Command == "" {
			return fmt.Errorf("command is required for custom type")
		}
		return nil
	}

	if c.SourceDir == "" {
		return fmt.Errorf("source_dir is required")
	}

	if c.OutputDir == "" {
		return fmt.Errorf("output_dir is required")
	}

	if c.Type == "angular" || c.Type == "gulp" {
		if c.DistFolder == "" {
			return fmt.Errorf("dist_folder is required for %s components", c.Type)
		}
	}

	if c.Type == "angular" && c.Context == "" {
		return fmt.Errorf("context is required for angular components")
	}

	if c.Type == "maven" && c.JavaVersion == "" {
		return fmt.Errorf("java_version is required for maven components")
	}

	return nil
}

func (c *Component) IsAngular() bool {
	return c.Type == "angular"
}

func (c *Component) IsGulp() bool {
	return c.Type == "gulp"
}

func (c *Component) IsMaven() bool {
	return c.Type == "maven"
}

func (c *Component) IsCustom() bool {
	return c.Type == "custom"
}
