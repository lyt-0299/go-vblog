package migrate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/audit"
	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/blog"
	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/cmdb"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/pkg/logger"
	"vblog-stage1-book-api/internal/rbac"
	"vblog-stage1-book-api/internal/release"
	"vblog-stage1-book-api/internal/store"
	"vblog-stage1-book-api/internal/user"
)

// Run opens only the database resources required by a migration. It deliberately
// avoids app.New, because application construction starts background components.
func Run(ctx context.Context, cfg config.Config) (err error) {
	log := logger.New(cfg.Log)
	db, err := store.OpenMySQL(ctx, cfg.Database, log)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get migration database handle: %w", err)
	}
	defer func() { err = errors.Join(err, sqlDB.Close()) }()
	return RunDB(ctx, db, log)
}

// RunDB is separated for focused SQLite tests. Vblog still uses GORM
// AutoMigrate at this stage, but it now runs as an explicit deployment step.
func RunDB(ctx context.Context, db *gorm.DB, log *slog.Logger) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := db.WithContext(ctx).AutoMigrate(
		&book.Book{},
		&user.User{},
		&auth.Token{},
		&blog.Blog{},
		&rbac.Role{},
		&rbac.Permission{},
		&rbac.UserRole{},
		&rbac.RolePermission{},
		&rbac.RoleScope{},
		&cmdb.Host{},
		&cmdb.AssetChange{},
		&cmdb.SyncRun{},
		&cmdb.Credential{},
		&audit.Event{},
		&audit.Outbox{},
		&release.Release{},
		&release.Approval{},
	); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	service := rbac.NewService(rbac.NewGormRepository(db), log)
	if err := service.Seed(ctx); err != nil {
		return fmt.Errorf("seed rbac: %w", err)
	}
	log.Info("database migration completed")
	return nil
}

// Verify checks the minimum schema contract without changing it. Vblog does
// not yet have a version table, so this is intentionally weaker than the
// versioned go-pipeline verifier.
func Verify(ctx context.Context, db *gorm.DB) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, model := range []any{
		&book.Book{}, &user.User{}, &auth.Token{}, &blog.Blog{},
		&rbac.Role{}, &cmdb.Host{}, &audit.Event{}, &audit.Outbox{},
		&release.Release{}, &release.Approval{},
	} {
		if !db.WithContext(ctx).Migrator().HasTable(model) {
			return fmt.Errorf("required table for %T is missing; run `vblog server migrate`", model)
		}
	}
	return nil
}
