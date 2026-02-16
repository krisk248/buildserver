package java

import (
	"fmt"
	"os"
	"path/filepath"
)

var javaVersionMap = map[string]string{
	"8":  "8.0.392-tem",
	"17": "17.0.10-tem",
}

func FindSDKMan() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	locations := []string{
		filepath.Join(homeDir, ".sdkman"),
		"/tts/.sdkman",
	}

	for _, loc := range locations {
		if _, err := os.Stat(loc); err == nil {
			return loc, nil
		}
	}

	return "", fmt.Errorf("SDKMAN installation not found")
}

func SetJavaVersion(version string) (map[string]string, error) {
	sdkmanDir, err := FindSDKMan()
	if err != nil {
		return nil, err
	}

	fullVersion, ok := javaVersionMap[version]
	if !ok {
		return nil, fmt.Errorf("unknown Java version: %s (supported: 8, 17)", version)
	}

	javaHome := filepath.Join(sdkmanDir, "candidates", "java", fullVersion)

	if _, err := os.Stat(javaHome); err != nil {
		return nil, fmt.Errorf("Java %s not found at %s: %w", version, javaHome, err)
	}

	env := make(map[string]string)
	env["JAVA_HOME"] = javaHome
	env["PATH"] = filepath.Join(javaHome, "bin") + ":" + os.Getenv("PATH")

	return env, nil
}

func GetJavaHome(version string) (string, error) {
	env, err := SetJavaVersion(version)
	if err != nil {
		return "", err
	}
	return env["JAVA_HOME"], nil
}
