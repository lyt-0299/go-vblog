package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestVersionCommands(t *testing.T) {
	// tests 把命令参数与预期输出放在一起；每个子测试创建新的 Cobra Root。
	tests := []struct {
		name string
		args []string
	}{
		{name: "root version", args: []string{"version"}},
		{name: "server version", args: []string{"server", "version"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// command 的类型是 *cobra.Command；每个子测试重新创建，避免参数和输出状态互相污染。
			command := NewRootCommand(VersionInfo{
				Version:   "0.6.0",
				Commit:    "abc1234",
				BuildTime: "2026-07-10T00:00:00Z",
			})
			var output bytes.Buffer
			// Cobra 的输出 Writer 和参数都由测试显式注入，因此不读取真实终端和 os.Args。
			command.SetOut(&output)
			command.SetArgs(tt.args)

			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			want := "version=0.6.0 commit=abc1234 build_time=2026-07-10T00:00:00Z\n"
			if output.String() != want {
				t.Fatalf("output = %q, want %q", output.String(), want)
			}
		})
	}
}

func TestStartCommandReportsConfigErrorBeforeOpeningDatabase(t *testing.T) {
	// 这个用例只验证错误发生顺序：缺失配置应在尝试建立数据库连接之前被发现。
	command := NewRootCommand(VersionInfo{})
	command.SetArgs([]string{"server", "start", "--config", "testdata/missing.json"})

	err := command.Execute()
	if err == nil {
		t.Fatal("expected missing config error")
	}
	if !strings.Contains(err.Error(), "read config") {
		t.Fatalf("expected config error, got %v", err)
	}
}

func TestCommandsRejectUnexpectedArguments(t *testing.T) {
	command := NewRootCommand(VersionInfo{})
	command.SetArgs([]string{"version", "extra"})

	if err := command.Execute(); err == nil {
		t.Fatal("expected unexpected argument error")
	}
}

func TestCheckConfigTextDoesNotExposeDSN(t *testing.T) {
	t.Setenv("BOOK_API_HTTP_ADDR", "")
	t.Setenv("BOOK_API_DB_DSN", "")
	t.Setenv("BOOK_API_LOG_LEVEL", "")

	command := NewRootCommand(VersionInfo{})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"server", "check-config", "--config", "testdata/valid-config.json"})

	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "config ok:") || !strings.Contains(output.String(), "http_addr=:18081") {
		t.Fatalf("unexpected text output: %q", output.String())
	}
	if strings.Contains(output.String(), "test:test@") || strings.Contains(output.String(), "dsn") {
		t.Fatalf("output exposed database credentials: %q", output.String())
	}
}

func TestCheckConfigJSONCanBeConsumedByAutomation(t *testing.T) {
	t.Setenv("BOOK_API_HTTP_ADDR", "")
	t.Setenv("BOOK_API_DB_DSN", "")
	t.Setenv("BOOK_API_LOG_LEVEL", "")

	command := NewRootCommand(VersionInfo{})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"server", "check-config", "--config", "testdata/valid-config.json", "--output", "json"})

	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}

	var result configCheckResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("decode command output: %v", err)
	}
	if result.AppName != "vblog-cli-test" || result.HTTPAddr != ":18081" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if strings.Contains(output.String(), "dsn") || strings.Contains(output.String(), "test:test@") {
		t.Fatalf("JSON output exposed database credentials: %q", output.String())
	}
}

func TestCheckConfigRejectsUnknownOutputFormat(t *testing.T) {
	command := NewRootCommand(VersionInfo{})
	command.SetArgs([]string{"server", "check-config", "--output", "yaml"})

	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "output must be text or json") {
		t.Fatalf("expected output format error, got %v", err)
	}
}
