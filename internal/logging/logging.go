package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/fatih/color"
)

type Logger struct {
	*slog.Logger
	file *os.File
}

func SetupLogger(level, logDir string) (*slog.Logger, error) {
	var logLevel slog.Level
	switch level {
	case "debug":
		logLevel = slog.LevelDebug
	case "info":
		logLevel = slog.LevelInfo
	case "warn", "warning":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	default:
		logLevel = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: logLevel,
	}

	var handler slog.Handler
	if isTerminal(os.Stdout) {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	logger := slog.New(handler)
	return logger, nil
}

func SetupBuildLogger(logDir, projectName string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Join(logDir, "builds"), 0755); err != nil {
		return nil, fmt.Errorf("failed to create log directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	logFile := filepath.Join(logDir, "builds", fmt.Sprintf("%s_%s.log", sanitizeProjectName(projectName), timestamp))

	f, err := os.Create(logFile)
	if err != nil {
		return nil, fmt.Errorf("failed to create log file: %w", err)
	}

	multiWriter := io.MultiWriter(os.Stdout, f)

	opts := &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}

	var handler slog.Handler
	if isTerminal(os.Stdout) {
		handler = slog.NewTextHandler(multiWriter, opts)
	} else {
		handler = slog.NewJSONHandler(multiWriter, opts)
	}

	logger := slog.New(handler)

	return &Logger{
		Logger: logger,
		file:   f,
	}, nil
}

func (l *Logger) Close() error {
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func sanitizeProjectName(name string) string {
	result := ""
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			result += string(r)
		} else if r == ' ' {
			result += "_"
		}
	}
	return result
}

func SanitizeProjectName(name string) string {
	return sanitizeProjectName(name)
}

var (
	Success = color.New(color.FgGreen, color.Bold).SprintFunc()
	Error   = color.New(color.FgRed, color.Bold).SprintFunc()
	Warning = color.New(color.FgYellow, color.Bold).SprintFunc()
	Info    = color.New(color.FgCyan).SprintFunc()
	Header  = color.New(color.FgCyan, color.Bold).SprintFunc()
)

func PrintSuccess(msg string) {
	fmt.Printf("%s %s\n", Success("✓"), msg)
}

func PrintError(msg string) {
	fmt.Printf("%s %s\n", Error("✗"), msg)
}

func PrintWarning(msg string) {
	fmt.Printf("%s %s\n", Warning("⚠"), msg)
}

func PrintInfo(msg string) {
	fmt.Printf("%s %s\n", Info("ℹ"), msg)
}

func PrintHeader(msg string) {
	fmt.Printf("\n%s\n", Header(msg))
}
