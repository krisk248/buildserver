package updater

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"buildserver/internal/logging"
)

type Updater struct {
	SourceDir   string
	BinaryPath  string
	ServiceName string
}

func New(sourceDir, binaryPath, serviceName string) *Updater {
	return &Updater{
		SourceDir:   sourceDir,
		BinaryPath:  binaryPath,
		ServiceName: serviceName,
	}
}

// CheckForUpdates runs git fetch and compares HEAD with origin/main
// Returns (hasUpdates bool, currentCommit string, latestCommit string, err error)
func (u *Updater) CheckForUpdates() (bool, string, string, error) {
	logging.PrintInfo("Fetching latest changes from origin...")

	fetchCmd := exec.Command("git", "fetch", "origin", "main")
	fetchCmd.Dir = u.SourceDir
	if err := fetchCmd.Run(); err != nil {
		return false, "", "", fmt.Errorf("git fetch failed: %w", err)
	}

	currentCommit, err := u.getCurrentCommit()
	if err != nil {
		return false, "", "", err
	}

	latestCommit, err := u.getLatestCommit()
	if err != nil {
		return false, "", "", err
	}

	hasUpdates := currentCommit != latestCommit

	return hasUpdates, currentCommit, latestCommit, nil
}

// Update pulls latest code, builds the binary, and restarts the service
func (u *Updater) Update() error {
	logging.PrintHeader("Updating Build Server")

	logging.PrintInfo("Pulling latest changes from origin/main...")
	pullCmd := exec.Command("git", "pull", "origin", "main")
	pullCmd.Dir = u.SourceDir
	var pullOut bytes.Buffer
	pullCmd.Stdout = &pullOut
	pullCmd.Stderr = &pullOut
	if err := pullCmd.Run(); err != nil {
		logging.PrintError(fmt.Sprintf("Git pull failed: %v\n%s", err, pullOut.String()))
		return fmt.Errorf("git pull failed: %w", err)
	}
	logging.PrintSuccess("Git pull completed")

	logging.PrintInfo(fmt.Sprintf("Building new binary: %s", u.BinaryPath))
	buildCmd := exec.Command("go", "build", "-o", u.BinaryPath, "./cmd/buildserver")
	buildCmd.Dir = u.SourceDir
	var buildOut bytes.Buffer
	buildCmd.Stdout = &buildOut
	buildCmd.Stderr = &buildOut
	if err := buildCmd.Run(); err != nil {
		logging.PrintError(fmt.Sprintf("Build failed: %v\n%s", err, buildOut.String()))
		return fmt.Errorf("go build failed: %w", err)
	}
	logging.PrintSuccess("Binary built successfully")

	logging.PrintInfo(fmt.Sprintf("Restarting service: %s", u.ServiceName))
	restartCmd := exec.Command("sudo", "systemctl", "restart", u.ServiceName)
	var restartOut bytes.Buffer
	restartCmd.Stdout = &restartOut
	restartCmd.Stderr = &restartOut
	if err := restartCmd.Run(); err != nil {
		logging.PrintError(fmt.Sprintf("Service restart failed: %v\n%s", err, restartOut.String()))
		return fmt.Errorf("systemctl restart failed: %w", err)
	}
	logging.PrintSuccess("Service restarted successfully")

	return nil
}

func (u *Updater) getCurrentCommit() (string, error) {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = u.SourceDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get current commit: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (u *Updater) getLatestCommit() (string, error) {
	cmd := exec.Command("git", "rev-parse", "origin/main")
	cmd.Dir = u.SourceDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get latest commit: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
