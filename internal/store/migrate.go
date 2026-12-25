package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Migration adalah satu versi skema beserta statusnya di database.
type Migration struct {
	Name      string
	AppliedAt *time.Time
}

func migrationNames() []string {
	files, _ := fs.Glob(migrationFS, "migrations/*.up.sql")
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = strings.TrimSuffix(strings.TrimPrefix(f, "migrations/"), ".up.sql")
	}
	sort.Strings(names)
	return names
}

// MigrationStatus mendaftar semua migrasi dan kapan dijalankan.
func (s *Store) MigrationStatus(ctx context.Context) ([]Migration, error) {
	return migrationStatus(ctx, s.db)
}

type querier interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func migrationStatus(ctx context.Context, q querier) ([]Migration, error) {
	_, err := q.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name VARCHAR(100) NOT NULL PRIMARY KEY,
		applied_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT name, applied_at FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	applied := map[string]time.Time{}
	for rows.Next() {
		var name string
		var at time.Time
		if err := rows.Scan(&name, &at); err != nil {
			return nil, err
		}
		applied[name] = at
	}
	var out []Migration
	for _, name := range migrationNames() {
		m := Migration{Name: name}
		if at, ok := applied[name]; ok {
			m.AppliedAt = &at
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MigrateUp menjalankan semua migrasi yang belum jalan.
func (s *Store) MigrateUp(ctx context.Context) (done []string, err error) {
	err = s.withMigrationLock(ctx, func(conn *sql.Conn) error {
		all, err := migrationStatus(ctx, conn)
		if err != nil {
			return err
		}
		for _, m := range all {
			if m.AppliedAt != nil {
				continue
			}
			if err := runSQL(ctx, conn, m.Name+".up.sql"); err != nil {
				return err
			}
			if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES (?)`, m.Name); err != nil {
				return err
			}
			done = append(done, m.Name)
		}
		return nil
	})
	return done, err
}

// MigrateDown membatalkan satu migrasi terakhir. Datanya ikut terhapus.
func (s *Store) MigrateDown(ctx context.Context) (name string, err error) {
	err = s.withMigrationLock(ctx, func(conn *sql.Conn) error {
		all, err := migrationStatus(ctx, conn)
		if err != nil {
			return err
		}
		for _, m := range all {
			if m.AppliedAt != nil {
				name = m.Name
			}
		}
		if name == "" {
			return nil
		}
		if err := runSQL(ctx, conn, name+".down.sql"); err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, `DELETE FROM schema_migrations WHERE name = ?`, name)
		return err
	})
	return name, err
}

// withMigrationLock mencegah dua proses menjalankan migrasi bersamaan.
func (s *Store) withMigrationLock(ctx context.Context, f func(*sql.Conn) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(CONCAT(DATABASE(), '.migrate'), 10)`).Scan(&got); err != nil {
		return err
	}
	if got.Int64 != 1 {
		return fmt.Errorf("migrasi lain sedang berjalan")
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `DO RELEASE_LOCK(CONCAT(DATABASE(), '.migrate'))`)
	return f(conn)
}

func runSQL(ctx context.Context, conn *sql.Conn, file string) error {
	b, err := migrationFS.ReadFile("migrations/" + file)
	if err != nil {
		return err
	}
	var sqlText strings.Builder
	for line := range strings.Lines(string(b)) {
		if !strings.HasPrefix(line, "--") { // catatan boleh memuat apa saja
			sqlText.WriteString(line)
		}
	}
	for _, stmt := range strings.Split(sqlText.String(), ";\n") {
		if stmt = strings.TrimSpace(stmt); stmt == "" {
			continue
		}
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return nil
}
