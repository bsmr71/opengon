package dbstudio

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"

	"opengon/internal/cmdutil"
)

// Session represents a saved database connection (like HeidiSQL Session Manager).
type Session struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Driver   string `json:"driver"` // "mysql" or "postgres"
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	Comment  string `json:"comment"`
}

// ConnConfig holds active connection parameters.
type ConnConfig struct {
	Driver   string `json:"driver"` // "mysql" or "postgres"
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
}

// DatabaseOverview summarizes a database (like HeidiSQL's Databases tab).
type DatabaseOverview struct {
	Name      string `json:"name"`
	Tables    int64  `json:"tables"`
	SizeMB    string `json:"sizeMb"`
	Collation string `json:"collation"`
}

// QueryResult represents the result of an SQL query or table preview.
type QueryResult struct {
	Columns      []string   `json:"columns"`
	Rows         [][]string `json:"rows"`
	AffectedRows int64      `json:"affectedRows"`
	DurationMs   int64      `json:"durationMs"`
	Message      string     `json:"message"`
	ExecutedSQL  string     `json:"executedSql"`
}

// TableInfo summarizes a table inside a database.
type TableInfo struct {
	Name   string `json:"name"`
	Engine string `json:"engine"`
	Rows   int64  `json:"rows"`
}

// Manager manages saved sessions and MySQL/MariaDB + PostgreSQL execution.
type Manager struct {
	mu           sync.RWMutex
	sessionsPath string
}

func NewManager(rootDir string) *Manager {
	p := filepath.Join(rootDir, "usr", "db-sessions.json")
	m := &Manager{sessionsPath: p}
	m.ensureDefaultSessions()
	return m
}

func (m *Manager) ensureDefaultSessions() {
	if _, err := os.Stat(m.sessionsPath); err == nil {
		return
	}
	defaults := []Session{
		{
			ID:      "opengon-mysql",
			Name:    "OpenGon.MySQL",
			Driver:  "mysql",
			Host:    "127.0.0.1",
			Port:    3306,
			User:    "root",
			Comment: "Default local MySQL / MariaDB connection",
		},
		{
			ID:       "opengon-postgres",
			Name:     "OpenGon.PostgreSQL",
			Driver:   "postgres",
			Host:     "127.0.0.1",
			Port:     5432,
			User:     "postgres",
			Database: "postgres",
			Comment:  "Default local PostgreSQL connection",
		},
	}
	_ = m.writeSessions(defaults)
}

func (m *Manager) ListSessions() []Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	raw, err := os.ReadFile(m.sessionsPath)
	if err != nil {
		return []Session{}
	}
	var list []Session
	if err := json.Unmarshal(raw, &list); err != nil {
		return []Session{}
	}
	return list
}

func (m *Manager) SaveSession(s Session) ([]Session, error) {
	list := m.ListSessions()
	if strings.TrimSpace(s.Name) == "" {
		return list, fmt.Errorf("session name is required")
	}
	if s.Driver == "" {
		s.Driver = "mysql"
	}
	if s.Host == "" {
		s.Host = "127.0.0.1"
	}
	if s.Port == 0 {
		if s.Driver == "postgres" {
			s.Port = 5432
		} else {
			s.Port = 3306
		}
	}
	if s.ID == "" {
		s.ID = fmt.Sprintf("sess-%d", time.Now().UnixNano())
	}

	found := false
	for i := range list {
		if list[i].ID == s.ID {
			list[i] = s
			found = true
			break
		}
	}
	if !found {
		list = append(list, s)
	}
	if err := m.writeSessions(list); err != nil {
		return list, err
	}
	return list, nil
}

func (m *Manager) DeleteSession(id string) ([]Session, error) {
	list := m.ListSessions()
	out := make([]Session, 0, len(list))
	for _, s := range list {
		if s.ID != id {
			out = append(out, s)
		}
	}
	if err := m.writeSessions(out); err != nil {
		return list, err
	}
	return out, nil
}

func (m *Manager) writeSessions(list []Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(m.sessionsPath), 0o755)
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.sessionsPath, data, 0o644)
}

func (m *Manager) open(c ConnConfig) (*sql.DB, error) {
	driver := c.Driver
	if driver == "" {
		driver = "mysql"
	}
	host := c.Host
	if host == "" {
		host = "127.0.0.1"
	}

	var dsn string
	if driver == "postgres" {
		port := c.Port
		if port == 0 {
			port = 5432
		}
		user := c.User
		if user == "" {
			user = "postgres"
		}
		dbName := c.Database
		if dbName == "" {
			dbName = "postgres"
		}
		dsn = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable connect_timeout=3",
			host, port, user, c.Password, dbName)
	} else {
		port := c.Port
		if port == 0 {
			port = 3306
		}
		user := c.User
		if user == "" {
			user = "root"
		}
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?timeout=3s&readTimeout=10s&parseTime=true&multiStatements=true",
			user, c.Password, host, port, c.Database)
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// TestConnection verifies credentials and returns the server version.
func (m *Manager) TestConnection(c ConnConfig) (string, error) {
	db, err := m.open(c)
	if err != nil {
		return "", err
	}
	defer db.Close()

	var version string
	if err := db.QueryRow("SELECT VERSION()").Scan(&version); err != nil {
		return "Connected", nil
	}
	if len(version) > 48 {
		version = version[:48]
	}
	return version, nil
}

// ListDatabasesOverview returns databases with table counts, size, and collation (like HeidiSQL).
func (m *Manager) ListDatabasesOverview(c ConnConfig) ([]DatabaseOverview, error) {
	if c.Driver == "postgres" {
		db, err := m.open(c)
		if err != nil {
			return nil, err
		}
		defer db.Close()

		rows, err := db.Query(`
			SELECT d.datname,
			       ROUND(pg_database_size(d.datname) / 1024.0 / 1024.0, 2)::text,
			       COALESCE(d.datcollate, '')
			FROM pg_database d
			WHERE d.datistemplate = false
			ORDER BY d.datname`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		out := make([]DatabaseOverview, 0)
		for rows.Next() {
			var d DatabaseOverview
			if err := rows.Scan(&d.Name, &d.SizeMB, &d.Collation); err == nil {
				d.SizeMB += " MB"
				out = append(out, d)
			}
		}
		return out, nil
	}

	// MySQL / MariaDB
	c.Database = ""
	db, err := m.open(c)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT s.SCHEMA_NAME,
		       COUNT(t.TABLE_NAME) AS tbl_count,
		       ROUND(COALESCE(SUM(t.DATA_LENGTH + t.INDEX_LENGTH), 0) / 1024 / 1024, 2) AS size_mb,
		       COALESCE(s.DEFAULT_COLLATION_NAME, '')
		FROM information_schema.SCHEMATA s
		LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = s.SCHEMA_NAME
		GROUP BY s.SCHEMA_NAME, s.DEFAULT_COLLATION_NAME
		ORDER BY s.SCHEMA_NAME`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DatabaseOverview, 0)
	for rows.Next() {
		var d DatabaseOverview
		if err := rows.Scan(&d.Name, &d.Tables, &d.SizeMB, &d.Collation); err == nil {
			d.SizeMB += " MB"
			out = append(out, d)
		}
	}
	return out, nil
}

// CreateDatabase creates a new database on MySQL or PostgreSQL.
func (m *Manager) CreateDatabase(c ConnConfig, name string) error {
	clean := sanitizeIdent(name)
	if clean == "" {
		return fmt.Errorf("invalid database name")
	}
	if c.Driver == "postgres" {
		c.Database = "postgres"
		db, err := m.open(c)
		if err != nil {
			return err
		}
		defer db.Close()
		_, err = db.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, clean))
		return err
	}

	c.Database = ""
	db, err := m.open(c)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", clean))
	return err
}

// DropDatabase deletes a non-system database.
func (m *Manager) DropDatabase(c ConnConfig, name string) error {
	clean := sanitizeIdent(name)
	switch strings.ToLower(clean) {
	case "", "mysql", "information_schema", "performance_schema", "sys", "postgres":
		return fmt.Errorf("cannot drop system database %q", name)
	}
	if c.Driver == "postgres" {
		c.Database = "postgres"
		db, err := m.open(c)
		if err != nil {
			return err
		}
		defer db.Close()
		_, err = db.Exec(fmt.Sprintf(`DROP DATABASE "%s"`, clean))
		return err
	}

	c.Database = ""
	db, err := m.open(c)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(fmt.Sprintf("DROP DATABASE `%s`", clean))
	return err
}

// ListTables returns all tables in the selected database.
func (m *Manager) ListTables(c ConnConfig) ([]TableInfo, error) {
	if c.Database == "" {
		return []TableInfo{}, nil
	}
	db, err := m.open(c)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var rows *sql.Rows
	if c.Driver == "postgres" {
		rows, err = db.Query(`
			SELECT tablename, 'PostgreSQL', 0
			FROM pg_tables
			WHERE schemaname = 'public'
			ORDER BY tablename`)
	} else {
		rows, err = db.Query(`
			SELECT TABLE_NAME, COALESCE(ENGINE, ''), COALESCE(TABLE_ROWS, 0)
			FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = ?
			ORDER BY TABLE_NAME`, c.Database)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TableInfo, 0)
	for rows.Next() {
		var t TableInfo
		if err := rows.Scan(&t.Name, &t.Engine, &t.Rows); err == nil {
			out = append(out, t)
		}
	}
	return out, nil
}

// BrowseTable returns up to `limit` rows from a table.
func (m *Manager) BrowseTable(c ConnConfig, table string, limit int) (QueryResult, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	clean := sanitizeIdent(table)
	if clean == "" {
		return QueryResult{}, fmt.Errorf("invalid table name")
	}
	q := fmt.Sprintf("SELECT * FROM `%s` LIMIT %d;", clean, limit)
	if c.Driver == "postgres" {
		q = fmt.Sprintf(`SELECT * FROM "%s" LIMIT %d;`, clean, limit)
	}
	return m.ExecuteQuery(c, q)
}

// DescribeTable returns column definitions for a table.
func (m *Manager) DescribeTable(c ConnConfig, table string) (QueryResult, error) {
	clean := sanitizeIdent(table)
	if clean == "" {
		return QueryResult{}, fmt.Errorf("invalid table name")
	}
	if c.Driver == "postgres" {
		q := fmt.Sprintf(`SELECT column_name, data_type, is_nullable, column_default FROM information_schema.columns WHERE table_schema = 'public' AND table_name = '%s' ORDER BY ordinal_position;`, clean)
		return m.ExecuteQuery(c, q)
	}
	return m.ExecuteQuery(c, fmt.Sprintf("DESCRIBE `%s`;", clean))
}

// ExecuteQuery runs an arbitrary SQL statement on MySQL or PostgreSQL.
func (m *Manager) ExecuteQuery(c ConnConfig, query string) (QueryResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return QueryResult{}, fmt.Errorf("SQL query is empty")
	}

	db, err := m.open(c)
	if err != nil {
		return QueryResult{}, err
	}
	defer db.Close()

	start := time.Now()
	upper := strings.ToUpper(q)
	isSelectLike := strings.HasPrefix(upper, "SELECT") ||
		strings.HasPrefix(upper, "SHOW") ||
		strings.HasPrefix(upper, "DESCRIBE") ||
		strings.HasPrefix(upper, "DESC") ||
		strings.HasPrefix(upper, "EXPLAIN") ||
		strings.HasPrefix(upper, "WITH")

	if !isSelectLike {
		res, err := db.Exec(q)
		if err != nil {
			return QueryResult{}, err
		}
		affected, _ := res.RowsAffected()
		return QueryResult{
			AffectedRows: affected,
			DurationMs:   time.Since(start).Milliseconds(),
			Message:      fmt.Sprintf("Query OK (%d row(s) affected)", affected),
			ExecutedSQL:  q,
		}, nil
	}

	rows, err := db.Query(q)
	if err != nil {
		return QueryResult{}, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{}, err
	}

	resultRows := make([][]string, 0)
	rawVals := make([]interface{}, len(cols))
	scanArgs := make([]interface{}, len(cols))
	for i := range rawVals {
		scanArgs[i] = &rawVals[i]
	}

	for rows.Next() {
		if err := rows.Scan(scanArgs...); err != nil {
			return QueryResult{}, err
		}
		row := make([]string, len(cols))
		for i, v := range rawVals {
			if v == nil {
				row[i] = "NULL"
			} else if b, ok := v.([]byte); ok {
				s := string(b)
				if len(s) > 200 {
					s = s[:200] + "…"
				}
				row[i] = s
			} else {
				s := fmt.Sprintf("%v", v)
				if len(s) > 200 {
					s = s[:200] + "…"
				}
				row[i] = s
			}
		}
		resultRows = append(resultRows, row)
		if len(resultRows) >= 500 {
			break
		}
	}

	return QueryResult{
		Columns:     cols,
		Rows:        resultRows,
		DurationMs:  time.Since(start).Milliseconds(),
		Message:     fmt.Sprintf("%d row(s) returned", len(resultRows)),
		ExecutedSQL: q,
	}, nil
}

func sanitizeIdent(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ExportDatabase dumps a MySQL/MariaDB or PostgreSQL database to a timestamped .sql file,
// validating exit status and removing any partial/empty file on error (fixes Laragon #1627).
func (m *Manager) ExportDatabase(c ConnConfig, backupsDir string) (string, error) {
	dbName := sanitizeIdent(c.Database)
	if dbName == "" {
		return "", fmt.Errorf("select a database to export")
	}
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		return "", err
	}

	ts := time.Now().Format("20060102-150405")
	outPath := filepath.Join(backupsDir, fmt.Sprintf("%s_%s.sql", dbName, ts))

	var cmd *exec.Cmd
	if c.Driver == "postgres" {
		bin, err := exec.LookPath("pg_dump")
		if err != nil {
			return "", fmt.Errorf("pg_dump not found in PATH")
		}
		port := c.Port
		if port == 0 {
			port = 5432
		}
		user := c.User
		if user == "" {
			user = "postgres"
		}
		cmd = exec.Command(bin, "-h", c.Host, "-p", fmt.Sprintf("%d", port), "-U", user, "-f", outPath, dbName)
		if c.Password != "" {
			cmd.Env = append(os.Environ(), "PGPASSWORD="+c.Password)
		}
	} else {
		bin, err := exec.LookPath("mysqldump")
		if err != nil {
			bin, err = exec.LookPath("mariadb-dump")
			if err != nil {
				return "", fmt.Errorf("mysqldump / mariadb-dump not found in PATH")
			}
		}
		port := c.Port
		if port == 0 {
			port = 3306
		}
		user := c.User
		if user == "" {
			user = "root"
		}
		args := []string{"-h", c.Host, "-P", fmt.Sprintf("%d", port), "-u", user, "--single-transaction", "--routines", "--triggers", "--result-file=" + outPath, dbName}
		if c.Password != "" {
			args = append([]string{"-p" + c.Password}, args...)
		}
		cmd = exec.Command(bin, args...)
	}

	cmdutil.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(outPath) // Never leave partial/corrupt dump on failure
		return "", fmt.Errorf("export failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		_ = os.Remove(outPath)
		return "", fmt.Errorf("export produced an empty file")
	}
	return outPath, nil
}

// ImportSQLFile executes a .sql dump file against the selected database.
func (m *Manager) ImportSQLFile(c ConnConfig, sqlPath string) (QueryResult, error) {
	raw, err := os.ReadFile(sqlPath)
	if err != nil {
		return QueryResult{}, err
	}
	return m.ExecuteQuery(c, string(raw))
}
