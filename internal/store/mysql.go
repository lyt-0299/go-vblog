package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/config"
)

func OpenMySQL(ctx context.Context, dbCfg config.DatabaseConfig, log *slog.Logger) (*gorm.DB, error) {
	if dbCfg.Driver != "mysql" {
		return nil, fmt.Errorf("unsupported database driver: %s", dbCfg.Driver)
	}
	if dbCfg.DSN == "" {
		return nil, fmt.Errorf("mysql dsn is empty")
	}

	// TranslateError 把 MySQL 1062 等方言错误翻译为 GORM 的稳定错误。
	// 上层才能用 errors.Is(err, gorm.ErrDuplicatedKey) 稳定返回 409，
	// 而不是依赖 MySQL 驱动的错误文字或数字类型。
	db, err := gorm.Open(mysql.Open(dbCfg.DSN), &gorm.Config{TranslateError: true})
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get mysql sql db: %w", err)
	}

	if dbCfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(dbCfg.MaxOpenConns)
	}
	if dbCfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(dbCfg.MaxIdleConns)
	}
	sqlDB.SetConnMaxLifetime(dbCfg.ConnMaxLifetimeDuration())
	sqlDB.SetConnMaxIdleTime(dbCfg.ConnMaxIdleTimeDuration())

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}

	log.Info("mysql connected",
		"driver", dbCfg.Driver,
		"max_open_conns", dbCfg.MaxOpenConns,
		"max_idle_conns", dbCfg.MaxIdleConns,
		"conn_max_lifetime", dbCfg.ConnMaxLifetime,
		"conn_max_idle_time", dbCfg.ConnMaxIdleTime,
	)
	return db, nil
}
