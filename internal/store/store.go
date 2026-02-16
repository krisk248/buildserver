package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Build struct {
	ID            string
	ProjectName   string
	ComponentName string
	Status        string
	Branch        string
	GitCommit     string
	GitMessage    string
	StartedAt     time.Time
	FinishedAt    time.Time
	DurationSecs  int
	LogFile       string
	TriggeredBy   string
	ArtifactPath  string
	CreatedAt     time.Time
}

type Store struct {
	db *sql.DB
}

func Open(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	store := &Store{db: db}

	if err := store.createTables(); err != nil {
		return nil, fmt.Errorf("failed to create tables: %w", err)
	}

	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) createTables() error {
	schema := `
	CREATE TABLE IF NOT EXISTS builds (
		id TEXT PRIMARY KEY,
		project_name TEXT NOT NULL,
		component_name TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'queued',
		branch TEXT DEFAULT '',
		git_commit TEXT DEFAULT '',
		git_message TEXT DEFAULT '',
		started_at DATETIME,
		finished_at DATETIME,
		duration_secs INTEGER DEFAULT 0,
		log_file TEXT DEFAULT '',
		triggered_by TEXT DEFAULT 'cli',
		artifact_path TEXT DEFAULT '',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_builds_project ON builds(project_name);
	CREATE INDEX IF NOT EXISTS idx_builds_status ON builds(status);
	CREATE INDEX IF NOT EXISTS idx_builds_created ON builds(created_at DESC);
	`

	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	// Migration: Add component_name column if it doesn't exist
	var columnExists bool
	err := s.db.QueryRow(`
		SELECT COUNT(*) > 0
		FROM pragma_table_info('builds')
		WHERE name = 'component_name'
	`).Scan(&columnExists)

	if err != nil {
		return err
	}

	if !columnExists {
		_, err = s.db.Exec(`ALTER TABLE builds ADD COLUMN component_name TEXT DEFAULT ''`)
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) CreateBuild(b *Build) error {
	query := `
		INSERT INTO builds (id, project_name, component_name, status, branch, git_commit, git_message,
			started_at, finished_at, duration_secs, log_file, triggered_by, artifact_path, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := s.db.Exec(query, b.ID, b.ProjectName, b.ComponentName, b.Status, b.Branch, b.GitCommit, b.GitMessage,
		b.StartedAt, b.FinishedAt, b.DurationSecs, b.LogFile, b.TriggeredBy, b.ArtifactPath, b.CreatedAt)

	return err
}

func (s *Store) UpdateBuild(b *Build) error {
	query := `
		UPDATE builds
		SET status = ?, component_name = ?, branch = ?, git_commit = ?, git_message = ?,
			started_at = ?, finished_at = ?, duration_secs = ?,
			log_file = ?, artifact_path = ?
		WHERE id = ?
	`

	_, err := s.db.Exec(query, b.Status, b.ComponentName, b.Branch, b.GitCommit, b.GitMessage,
		b.StartedAt, b.FinishedAt, b.DurationSecs, b.LogFile, b.ArtifactPath, b.ID)

	return err
}

func (s *Store) GetBuild(id string) (*Build, error) {
	query := `
		SELECT id, project_name, component_name, status, branch, git_commit, git_message,
			started_at, finished_at, duration_secs, log_file, triggered_by, artifact_path, created_at
		FROM builds
		WHERE id = ?
	`

	b := &Build{}
	var startedAt, finishedAt sql.NullTime

	err := s.db.QueryRow(query, id).Scan(
		&b.ID, &b.ProjectName, &b.ComponentName, &b.Status, &b.Branch, &b.GitCommit, &b.GitMessage,
		&startedAt, &finishedAt, &b.DurationSecs, &b.LogFile, &b.TriggeredBy, &b.ArtifactPath, &b.CreatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("build not found")
	}
	if err != nil {
		return nil, err
	}

	if startedAt.Valid {
		b.StartedAt = startedAt.Time
	}
	if finishedAt.Valid {
		b.FinishedAt = finishedAt.Time
	}

	return b, nil
}

func (s *Store) ListBuilds(projectName, status string, page, limit int) ([]Build, int, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	offset := (page - 1) * limit

	whereClause := "WHERE 1=1"
	args := []interface{}{}

	if projectName != "" {
		whereClause += " AND project_name = ?"
		args = append(args, projectName)
	}

	if status != "" {
		whereClause += " AND status = ?"
		args = append(args, status)
	}

	countQuery := "SELECT COUNT(*) FROM builds " + whereClause
	var total int
	err := s.db.QueryRow(countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, project_name, component_name, status, branch, git_commit, git_message,
			started_at, finished_at, duration_secs, log_file, triggered_by, artifact_path, created_at
		FROM builds
		` + whereClause + `
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`

	args = append(args, limit, offset)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	builds := []Build{}
	for rows.Next() {
		b := Build{}
		var startedAt, finishedAt sql.NullTime

		err := rows.Scan(
			&b.ID, &b.ProjectName, &b.ComponentName, &b.Status, &b.Branch, &b.GitCommit, &b.GitMessage,
			&startedAt, &finishedAt, &b.DurationSecs, &b.LogFile, &b.TriggeredBy, &b.ArtifactPath, &b.CreatedAt,
		)
		if err != nil {
			return nil, 0, err
		}

		if startedAt.Valid {
			b.StartedAt = startedAt.Time
		}
		if finishedAt.Valid {
			b.FinishedAt = finishedAt.Time
		}

		builds = append(builds, b)
	}

	return builds, total, nil
}

func (s *Store) GetLastSuccessfulBuild(projectName string) (*Build, error) {
	query := `
		SELECT id, project_name, component_name, status, branch, git_commit, git_message,
			started_at, finished_at, duration_secs, log_file, triggered_by, artifact_path, created_at
		FROM builds
		WHERE project_name = ? AND status = 'success'
		ORDER BY finished_at DESC
		LIMIT 1
	`

	b := &Build{}
	var startedAt, finishedAt sql.NullTime

	err := s.db.QueryRow(query, projectName).Scan(
		&b.ID, &b.ProjectName, &b.ComponentName, &b.Status, &b.Branch, &b.GitCommit, &b.GitMessage,
		&startedAt, &finishedAt, &b.DurationSecs, &b.LogFile, &b.TriggeredBy, &b.ArtifactPath, &b.CreatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if startedAt.Valid {
		b.StartedAt = startedAt.Time
	}
	if finishedAt.Valid {
		b.FinishedAt = finishedAt.Time
	}

	return b, nil
}

func (s *Store) GetProjectStats(projectName string) (total, success, failed int, avgDuration float64, err error) {
	query := `
		SELECT
			COUNT(*) as total,
			SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END) as success,
			SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) as failed,
			AVG(CASE WHEN status = 'success' THEN duration_secs ELSE NULL END) as avg_duration
		FROM builds
		WHERE project_name = ?
	`

	var avgDurationNull sql.NullFloat64
	err = s.db.QueryRow(query, projectName).Scan(&total, &success, &failed, &avgDurationNull)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	if avgDurationNull.Valid {
		avgDuration = avgDurationNull.Float64
	}

	return total, success, failed, avgDuration, nil
}

func (s *Store) GetOverallStats() (todayBuilds, totalBuilds int, successRate float64, err error) {
	today := time.Now().Format("2006-01-02")

	query := `
		SELECT
			COUNT(*) as total_builds,
			COALESCE(SUM(CASE WHEN DATE(created_at) = ? THEN 1 ELSE 0 END), 0) as today_builds,
			CASE WHEN COUNT(*) > 0
				THEN CAST(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END) AS REAL) / COUNT(*) * 100
				ELSE 0
			END as success_rate
		FROM builds
	`

	err = s.db.QueryRow(query, today).Scan(&totalBuilds, &todayBuilds, &successRate)
	if err != nil {
		return 0, 0, 0, err
	}

	return todayBuilds, totalBuilds, successRate, nil
}
