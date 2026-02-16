package migrate

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

var projectGroupings = map[string][]string{
	"adxsip":              {"adxsip_backend", "adxsip_back-office", "adx-sip", "adx-sip_iws_ui"},
	"adxipo":              {"iws"},
	"arc":                 {"arc_bo", "arc_iws"},
	"brhub":               {"brhub_backend", "brhub_bo", "brhub_iws"},
	"cms":                 {"cms_bo"},
	"investor-onboarding": {"investoronboarding_bo_client", "investoronboarding_bo_server", "investoronboarding_iws_client", "investoronboarding_iws_server"},
	"ipo-mig":             {"tts-cap", "ttscap_backend"},
	"mbank":               {"mbank_backend", "mbank_frontend"},
	"mock":                {"mock_services"},
	"tts-re-ksa":          {"re_iws", "tts-re", "ttsre-ksa_backend"},
}

type ConfProject struct {
	Name        string
	Type        string
	BuildDir    string
	OutputDir   string
	Context     string
	DistFolder  string
	NPMInstall  string
	ClearOutput string
	Branch      string
	WarFile     string
	JavaVersion string
	ExplodedDir string
	PropsFile   string
	SkipTests   string
	ExtraArgs   string
}

type TOMLProjectGroup struct {
	Project struct {
		Name        string   `toml:"name"`
		Description string   `toml:"description,omitempty"`
		Tags        []string `toml:"tags,omitempty"`
	} `toml:"project"`

	Components []TOMLComponent `toml:"components"`
}

type TOMLComponent struct {
	Name      string `toml:"name"`
	Type      string `toml:"type"`
	SourceDir string `toml:"source_dir"`
	OutputDir string `toml:"output_dir"`
	Branch    string `toml:"branch,omitempty"`
	AutoPull  bool   `toml:"auto_pull"`

	// Angular/Gulp specific
	NPMInstall bool   `toml:"npm_install,omitempty"`
	Context    string `toml:"context,omitempty"`
	DistFolder string `toml:"dist_folder,omitempty"`

	// Maven specific
	JavaVersion string `toml:"java_version,omitempty"`
	WarFile     string `toml:"war_file,omitempty"`
	ExplodedDir string `toml:"exploded_dir,omitempty"`
	PropsFile   string `toml:"props_file,omitempty"`
	SkipTests   bool   `toml:"skip_tests,omitempty"`
	ExtraArgs   string `toml:"extra_args,omitempty"`

	// Common
	ClearBeforeDeploy bool `toml:"clear_before_deploy,omitempty"`

	// Hooks
	PreBuild  string `toml:"pre_build,omitempty"`
	PostBuild string `toml:"post_build,omitempty"`
	OnFailure string `toml:"on_failure,omitempty"`
}

func ParseConfFile(path string) (*ConfProject, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open conf file: %w", err)
	}
	defer file.Close()

	conf := &ConfProject{}
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), "\"'")

		switch key {
		case "NAME":
			conf.Name = value
		case "TYPE":
			conf.Type = value
		case "BUILD_DIR":
			conf.BuildDir = value
		case "OUTPUT_DIR":
			conf.OutputDir = value
		case "CONTEXT":
			conf.Context = value
		case "DIST_FOLDER":
			conf.DistFolder = value
		case "NPM_INSTALL":
			conf.NPMInstall = value
		case "CLEAR_OUTPUT":
			conf.ClearOutput = value
		case "BRANCH":
			conf.Branch = value
		case "WAR_FILE":
			conf.WarFile = value
		case "JAVA_VERSION":
			conf.JavaVersion = value
		case "EXPLODED_DIR":
			conf.ExplodedDir = value
		case "PROPS_FILE":
			conf.PropsFile = value
		case "SKIP_TESTS":
			conf.SkipTests = value
		case "EXTRA_ARGS":
			conf.ExtraArgs = value
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading conf file: %w", err)
	}

	return conf, nil
}

func ConvertToComponent(conf *ConfProject) TOMLComponent {
	comp := TOMLComponent{}

	comp.Name = conf.Name
	comp.Type = conf.Type
	comp.SourceDir = conf.BuildDir
	comp.OutputDir = conf.OutputDir
	comp.Branch = conf.Branch
	comp.AutoPull = true

	comp.NPMInstall = strings.ToLower(conf.NPMInstall) == "yes"
	comp.Context = conf.Context
	comp.DistFolder = conf.DistFolder

	comp.JavaVersion = conf.JavaVersion
	comp.WarFile = conf.WarFile
	comp.ExplodedDir = conf.ExplodedDir
	comp.PropsFile = conf.PropsFile
	comp.SkipTests = strings.ToLower(conf.SkipTests) != "no"
	comp.ExtraArgs = conf.ExtraArgs

	comp.ClearBeforeDeploy = strings.ToLower(conf.ClearOutput) == "yes"

	return comp
}

func findProjectGroup(confName string) string {
	for groupName, components := range projectGroupings {
		for _, component := range components {
			if component == confName {
				return groupName
			}
		}
	}
	return ""
}

func MigrateDirectory(fromDir, toDir string) (int, error) {
	entries, err := os.ReadDir(fromDir)
	if err != nil {
		return 0, fmt.Errorf("failed to read source directory: %w", err)
	}

	// Parse all conf files
	confProjects := make(map[string]*ConfProject)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".conf") {
			continue
		}

		confPath := filepath.Join(fromDir, entry.Name())
		conf, err := ParseConfFile(confPath)
		if err != nil {
			fmt.Printf("Warning: failed to parse %s: %v\n", entry.Name(), err)
			continue
		}

		if conf.Name == "" {
			fmt.Printf("Warning: %s missing NAME field\n", entry.Name())
			continue
		}

		confProjects[conf.Name] = conf
	}

	// Group by project
	groups := make(map[string]*TOMLProjectGroup)

	for confName, conf := range confProjects {
		groupName := findProjectGroup(confName)
		if groupName == "" {
			// Skip ungrouped projects (like template)
			fmt.Printf("Skipping ungrouped config: %s\n", confName)
			continue
		}

		if groups[groupName] == nil {
			groups[groupName] = &TOMLProjectGroup{}
			groups[groupName].Project.Name = groupName
			groups[groupName].Project.Description = fmt.Sprintf("%s project", groupName)
		}

		component := ConvertToComponent(conf)
		groups[groupName].Components = append(groups[groupName].Components, component)
	}

	// Write grouped TOML files
	if err := os.MkdirAll(toDir, 0755); err != nil {
		return 0, fmt.Errorf("failed to create output directory: %w", err)
	}

	count := 0
	for groupName, group := range groups {
		fileName := sanitizeFileName(groupName) + ".toml"
		outputPath := filepath.Join(toDir, fileName)

		file, err := os.Create(outputPath)
		if err != nil {
			return count, fmt.Errorf("failed to create %s: %w", fileName, err)
		}

		encoder := toml.NewEncoder(file)
		if err := encoder.Encode(group); err != nil {
			file.Close()
			return count, fmt.Errorf("failed to encode %s: %w", fileName, err)
		}

		file.Close()
		count++
		fmt.Printf("Created %s with %d components\n", fileName, len(group.Components))
	}

	return count, nil
}

func sanitizeFileName(name string) string {
	result := ""
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			result += string(r)
		} else if r == ' ' {
			result += "_"
		}
	}
	return strings.ToLower(result)
}
