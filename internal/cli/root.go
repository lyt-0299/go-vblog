package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"vblog-stage1-book-api/internal/app"
	"vblog-stage1-book-api/internal/config"
)

type VersionInfo struct {
	Version   string
	Commit    string
	BuildTime string
}

type configCheckResult struct {
	ConfigPath  string `json:"config_path"`
	AppName     string `json:"app_name"`
	Environment string `json:"environment"`
	HTTPAddr    string `json:"http_addr"`
	LogLevel    string `json:"log_level"`
	LogFormat   string `json:"log_format"`
	DBDriver    string `json:"db_driver"`
	AutoMigrate bool   `json:"auto_migrate"`
}

// NewRootCommand 组装 vblog 的根命令、全局参数和 server 子命令树。
func NewRootCommand(info VersionInfo) *cobra.Command {
	var configPath string

	root := &cobra.Command{
		Use:           "vblog",
		Short:         "Vblog operations development API",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// PersistentFlag 会被 server start/migrate 等后代命令继承。
	root.PersistentFlags().StringVar(&configPath, "config", "configs/config.json", "path to config file")

	versionCommand := newVersionCommand(info)
	root.AddCommand(versionCommand)
	root.AddCommand(newServerCommand(&configPath, info))
	return root
}

func newVersionCommand(info VersionInfo) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print build version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "version=%s commit=%s build_time=%s\n", info.Version, info.Commit, info.BuildTime)
		},
	}
}

func newServerCommand(configPath *string, info VersionInfo) *cobra.Command {
	serverCommand := &cobra.Command{
		Use:   "server",
		Short: "manage the HTTP server",
		Args:  cobra.NoArgs,
	}
	serverCommand.AddCommand(newStartCommand(configPath))
	serverCommand.AddCommand(newServerVersionCommand(info))
	serverCommand.AddCommand(newMigrateCommand(configPath))
	serverCommand.AddCommand(newCheckConfigCommand(configPath))
	return serverCommand
}

func newStartCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "start the HTTP server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Cobra 执行命令前已经解析参数，configPath 此时是最终配置路径。
			cfg, err := config.Load(*configPath)
			if err != nil {
				return err
			}
			// SIGINT 对应 Ctrl+C，SIGTERM 是进程管理器和容器常用的终止信号。
			signalCtx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			application, err := app.New(signalCtx, cfg)
			if err != nil {
				return err
			}
			if cfg.Database.AutoMigrate {
				if err := application.Migrate(signalCtx); err != nil {
					_ = application.Close(context.Background())
					return err
				}
			}
			return application.Run(signalCtx)
		},
	}
}

func newServerVersionCommand(info VersionInfo) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print build version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "version=%s commit=%s build_time=%s\n", info.Version, info.Commit, info.BuildTime)
		},
	}
}

func newMigrateCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "run database migrations",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(*configPath)
			if err != nil {
				return err
			}
			application, err := app.New(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer func() { _ = application.Close(context.Background()) }()
			return application.Migrate(cmd.Context())
		},
	}
}

func newCheckConfigCommand(configPath *string) *cobra.Command {
	var outputFormat string

	command := &cobra.Command{
		Use:   "check-config",
		Short: "validate configuration without opening the database",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if outputFormat != "text" && outputFormat != "json" {
				return fmt.Errorf("output must be text or json")
			}

			cfg, err := config.Load(*configPath)
			if err != nil {
				return err
			}

			// 只输出排障需要的非敏感摘要，不能把 database.dsn 等凭据写进终端或 CI 日志。
			result := configCheckResult{
				ConfigPath:  *configPath,
				AppName:     cfg.App.Name,
				Environment: cfg.App.Env,
				HTTPAddr:    cfg.HTTP.Addr,
				LogLevel:    cfg.Log.Level,
				LogFormat:   cfg.Log.Format,
				DBDriver:    cfg.Database.Driver,
				AutoMigrate: cfg.Database.AutoMigrate,
			}

			if outputFormat == "json" {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}

			_, err = fmt.Fprintf(
				cmd.OutOrStdout(),
				"config ok: path=%s app=%s env=%s http_addr=%s log_level=%s log_format=%s db_driver=%s auto_migrate=%t\n",
				result.ConfigPath,
				result.AppName,
				result.Environment,
				result.HTTPAddr,
				result.LogLevel,
				result.LogFormat,
				result.DBDriver,
				result.AutoMigrate,
			)
			return err
		},
	}

	// --output 只属于 check-config；start 和 migrate 不需要继承这个参数。
	command.Flags().StringVarP(&outputFormat, "output", "o", "text", "output format: text or json")
	return command
}
