package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"vblog-stage1-book-api/internal/app"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/doctor"
)

type VersionInfo struct {
	Version   string
	Commit    string
	BuildTime string
}

// NewRootCommand 组装 vblog 的根命令、全局参数和 server 子命令树。
func NewRootCommand(info VersionInfo) *cobra.Command {
	var configPath string

	root := &cobra.Command{
		Use:           "vblog",
		Short:         "Vblog operations development API",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// PersistentFlag 会被 server start/migrate 等后代命令继承。
	root.PersistentFlags().StringVar(&configPath, "config", "configs/config.json", "path to config file")

	versionCommand := newVersionCommand(info)
	root.AddCommand(versionCommand)
	root.AddCommand(newServerCommand(&configPath, info))
	root.AddCommand(newDoctorCommand(&configPath))
	return root
}

func newDoctorCommand(configPath *string) *cobra.Command {
	var readyURL string
	command := &cobra.Command{
		Use:   "doctor",
		Short: "validate local configuration and optional readiness endpoint",
		RunE: func(cmd *cobra.Command, _ []string) error {
			checks := []doctor.Check{doctor.ConfigCheck{Path: *configPath}}
			if readyURL != "" {
				checks = append(checks, doctor.HTTPCheck{URL: readyURL})
			}
			results := doctor.New(checks...).Run(cmd.Context())
			if err := doctor.WriteJSON(cmd.OutOrStdout(), results); err != nil {
				return fmt.Errorf("write doctor report: %w", err)
			}
			if !doctor.AllOK(results) {
				return fmt.Errorf("one or more doctor checks failed")
			}
			return nil
		},
	}
	command.Flags().StringVar(&readyURL, "ready-url", "", "optional readiness URL to probe")
	return command
}

func newVersionCommand(info VersionInfo) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print build version",
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "version=%s commit=%s build_time=%s\n", info.Version, info.Commit, info.BuildTime)
		},
	}
}

func newServerCommand(configPath *string, info VersionInfo) *cobra.Command {
	serverCommand := &cobra.Command{
		Use:   "server",
		Short: "manage the HTTP server",
	}
	serverCommand.AddCommand(newStartCommand(configPath))
	serverCommand.AddCommand(newServerVersionCommand(info))
	serverCommand.AddCommand(newMigrateCommand(configPath))
	return serverCommand
}

func newStartCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "start the HTTP server",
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
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "version=%s commit=%s build_time=%s\n", info.Version, info.Commit, info.BuildTime)
		},
	}
}

func newMigrateCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "run database migrations",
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
