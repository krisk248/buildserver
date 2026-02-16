package git

import (
	"bytes"
	"fmt"
	"os/exec"
)

func Fetch(dir string) error {
	cmd := exec.Command("git", "fetch")
	cmd.Dir = dir

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git fetch failed: %s: %w", stderr.String(), err)
	}

	return nil
}

func Pull(dir string) error {
	cmd := exec.Command("git", "pull")
	cmd.Dir = dir

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git pull failed: %s: %w", stderr.String(), err)
	}

	return nil
}

func Checkout(dir, branch string) error {
	if branch == "" {
		return nil
	}

	cmd := exec.Command("git", "checkout", branch)
	cmd.Dir = dir

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git checkout %s failed: %s: %w", branch, stderr.String(), err)
	}

	return nil
}

func GetCurrentBranch(dir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("failed to get current branch: %s: %w", stderr.String(), err)
	}

	return string(bytes.TrimSpace(stdout.Bytes())), nil
}

func GetLastCommit(dir string) (hash string, message string, err error) {
	cmd := exec.Command("git", "log", "-1", "--format=%H|%s")
	cmd.Dir = dir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("failed to get last commit: %s: %w", stderr.String(), err)
	}

	output := string(bytes.TrimSpace(stdout.Bytes()))
	parts := bytes.SplitN([]byte(output), []byte("|"), 2)

	if len(parts) >= 1 {
		hash = string(parts[0])
	}
	if len(parts) >= 2 {
		message = string(parts[1])
	}

	return hash, message, nil
}
