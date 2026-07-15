package migrate

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRunFileMigrationsAppliesAndRecordsChecksumUnderOneLock(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	migration := FileMigration{Version: 1, Name: "create_jobs", SQL: "CREATE TABLE jobs(id BIGINT PRIMARY KEY)"}

	mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?, ?)")).WithArgs("vblog:migrate", int64(5)).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(1))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT checksum FROM schema_migrations WHERE version = ?")).WithArgs(int64(1)).WillReturnError(sql.ErrNoRows)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(migration.SQL)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(int64(1), "create_jobs", MigrationChecksum(migration.SQL), false, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT RELEASE_LOCK(?)")).WithArgs("vblog:migrate").WillReturnRows(sqlmock.NewRows([]string{"released"}).AddRow(1))

	if err := RunFileMigrations(context.Background(), db, "vblog:migrate", 5*time.Second, []FileMigration{migration}); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunFileMigrationsRejectsChangedAppliedFile(t *testing.T) {
	db, mock, _ := sqlmock.New()
	t.Cleanup(func() { _ = db.Close() })
	migration := FileMigration{Version: 7, Name: "alter_hosts", SQL: "ALTER TABLE hosts ADD COLUMN zone VARCHAR(32)"}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?, ?)")).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(1))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT checksum FROM schema_migrations WHERE version = ?")).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"checksum"}).AddRow("old-checksum"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT RELEASE_LOCK(?)")).WillReturnRows(sqlmock.NewRows([]string{"released"}).AddRow(1))

	err := RunFileMigrations(context.Background(), db, "vblog:migrate", 0, []FileMigration{migration})
	if !errors.Is(err, ErrMigrationChecksum) {
		t.Fatalf("err=%v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRunFileMigrationsBusyLockThenLaterProcessCanTakeOver(t *testing.T) {
	db, mock, _ := sqlmock.New()
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?, ?)")).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(0))
	if err := RunFileMigrations(context.Background(), db, "vblog:migrate", 0, nil); !errors.Is(err, ErrMigrationLockBusy) {
		t.Fatalf("busy err=%v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?, ?)")).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(1))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT RELEASE_LOCK(?)")).WillReturnRows(sqlmock.NewRows([]string{"released"}).AddRow(1))
	if err := RunFileMigrations(context.Background(), db, "vblog:migrate", 0, nil); err != nil {
		t.Fatalf("takeover err=%v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
