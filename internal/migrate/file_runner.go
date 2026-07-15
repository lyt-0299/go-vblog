package migrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrMigrationLockBusy = errors.New("migration lock is held by another process")
	ErrMigrationChecksum = errors.New("applied migration checksum mismatch")
)

type FileMigration struct {
	Version      int64
	Name         string
	SQL          string
	Irreversible bool
}

func MigrationChecksum(sqlText string) string {
	// Hash the exact shipped bytes. Editing an applied file must be detected,
	// not normalized into looking equivalent.
	return fmt.Sprintf("%x", sha256.Sum256([]byte(sqlText)))
}

// RunFileMigrations pins one *sql.Conn for GET_LOCK, all migration statements
// and RELEASE_LOCK. MySQL releases the advisory lock if this session dies, so a
// later deploy can take over instead of leaving a permanent lock row.
func RunFileMigrations(ctx context.Context, db *sql.DB, lockName string, lockWait time.Duration, migrations []FileMigration) (err error) {
	if db == nil || strings.TrimSpace(lockName) == "" || lockWait < 0 {
		return errors.New("database, lock name and non-negative lock wait are required")
	}
	ordered, err := validateMigrations(migrations)
	if err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("pin migration connection: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	var acquired int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", lockName, int64(lockWait/time.Second)).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if acquired != 1 {
		return ErrMigrationLockBusy
	}
	defer func() {
		// Release is cleanup and must use the same pinned session even if the
		// request deadline expired. A short bound prevents shutdown hanging.
		releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var released int
		releaseErr := conn.QueryRowContext(releaseCtx, "SELECT RELEASE_LOCK(?)", lockName).Scan(&released)
		if releaseErr != nil || released != 1 {
			err = errors.Join(err, fmt.Errorf("release migration lock: released=%d: %w", released, releaseErr))
		}
	}()

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
version BIGINT PRIMARY KEY,
name VARCHAR(255) NOT NULL,
checksum CHAR(64) NOT NULL,
irreversible BOOLEAN NOT NULL DEFAULT FALSE,
applied_at TIMESTAMP NOT NULL
)`); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}
	for _, migration := range ordered {
		checksum := MigrationChecksum(migration.SQL)
		var appliedChecksum string
		err := conn.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = ?", migration.Version).Scan(&appliedChecksum)
		switch {
		case err == nil && appliedChecksum != checksum:
			return fmt.Errorf("%w: version=%d name=%s stored=%s current=%s", ErrMigrationChecksum, migration.Version, migration.Name, appliedChecksum, checksum)
		case err == nil:
			continue
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("read migration version %d: %w", migration.Version, err)
		}

		transaction, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", migration.Version, err)
		}
		if _, err := transaction.ExecContext(ctx, migration.SQL); err != nil {
			_ = transaction.Rollback()
			return fmt.Errorf("execute migration %d: %w", migration.Version, err)
		}
		if _, err := transaction.ExecContext(ctx,
			"INSERT INTO schema_migrations(version, name, checksum, irreversible, applied_at) VALUES (?, ?, ?, ?, ?)",
			migration.Version, migration.Name, checksum, migration.Irreversible, time.Now().UTC(),
		); err != nil {
			_ = transaction.Rollback()
			return fmt.Errorf("record migration %d: %w", migration.Version, err)
		}
		if err := transaction.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", migration.Version, err)
		}
	}
	return nil
}

func validateMigrations(input []FileMigration) ([]FileMigration, error) {
	ordered := append([]FileMigration(nil), input...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Version < ordered[j].Version })
	for index, migration := range ordered {
		if migration.Version <= 0 || strings.TrimSpace(migration.Name) == "" || strings.TrimSpace(migration.SQL) == "" {
			return nil, fmt.Errorf("migration version, name and SQL are required")
		}
		if index > 0 && ordered[index-1].Version == migration.Version {
			return nil, fmt.Errorf("duplicate migration version %d", migration.Version)
		}
	}
	return ordered, nil
}
