package system

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type DiskUsage struct {
	Path      string
	Total     uint64
	Used      uint64
	Available uint64
	Percent   float64
}

type SystemInfo struct {
	Hostname     string
	Uptime       string
	JavaVersions []string
	NodeVersion  string
	GoVersion    string
	DiskUsage    []DiskUsage
}

func GetSystemInfo() (*SystemInfo, error) {
	hostname, _ := os.Hostname()

	uptime := getUptime()

	javaVersions := detectJavaVersions()

	nodeVersion := getCommandOutput("node", "--version")
	if nodeVersion == "" {
		nodeVersion = "Not installed"
	}

	goVersion := getCommandOutput("go", "version")
	if goVersion != "" {
		parts := strings.Fields(goVersion)
		if len(parts) >= 3 {
			goVersion = parts[2]
		}
	} else {
		goVersion = "Not installed"
	}

	diskPaths := []string{"/", "/home", "/tts"}
	diskUsage, _ := GetDiskUsage(diskPaths)

	return &SystemInfo{
		Hostname:     hostname,
		Uptime:       uptime,
		JavaVersions: javaVersions,
		NodeVersion:  nodeVersion,
		GoVersion:    goVersion,
		DiskUsage:    diskUsage,
	}, nil
}

func GetDiskUsage(paths []string) ([]DiskUsage, error) {
	var result []DiskUsage

	for _, path := range paths {
		var stat syscall.Statfs_t
		err := syscall.Statfs(path, &stat)
		if err != nil {
			continue
		}

		total := stat.Blocks * uint64(stat.Bsize)
		available := stat.Bavail * uint64(stat.Bsize)
		used := total - (stat.Bfree * uint64(stat.Bsize))
		percent := 0.0
		if total > 0 {
			percent = float64(used) / float64(total) * 100
		}

		result = append(result, DiskUsage{
			Path:      path,
			Total:     total,
			Used:      used,
			Available: available,
			Percent:   percent,
		})
	}

	return result, nil
}

func getUptime() string {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return "Unknown"
	}

	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return "Unknown"
	}

	var seconds float64
	fmt.Sscanf(fields[0], "%f", &seconds)

	duration := time.Duration(seconds) * time.Second
	days := int(duration.Hours() / 24)
	hours := int(duration.Hours()) % 24
	minutes := int(duration.Minutes()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

func detectJavaVersions() []string {
	var versions []string

	sdkmanDir := filepath.Join(os.Getenv("HOME"), ".sdkman", "candidates", "java")
	entries, err := os.ReadDir(sdkmanDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() && entry.Name() != "current" {
				versions = append(versions, entry.Name())
			}
		}
	}

	if len(versions) == 0 {
		javaVersion := getCommandOutput("java", "-version")
		if javaVersion != "" {
			lines := strings.Split(javaVersion, "\n")
			if len(lines) > 0 {
				versions = append(versions, strings.TrimSpace(lines[0]))
			}
		}
	}

	if len(versions) == 0 {
		versions = append(versions, "Not detected")
	}

	return versions
}

func getCommandOutput(name string, args ...string) string {
	cmd := exec.Command(name, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}
