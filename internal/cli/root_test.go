package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vblog-stage1-book-api/internal/doctor"
)

func TestVersionCommands(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "root version", args: []string{"version"}},
		{name: "server version", args: []string{"server", "version"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := NewRootCommand(VersionInfo{
				Version:   "0.6.0",
				Commit:    "abc1234",
				BuildTime: "2026-07-10T00:00:00Z",
			})
			var output bytes.Buffer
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

func TestDoctorOfflineWritesOneHealthyJSONDocument(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	data, err := os.ReadFile("../../configs/config.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	command := NewRootCommand(VersionInfo{})
	var stdout bytes.Buffer
	command.SetOut(&stdout)
	command.SetArgs([]string{"--config", configPath, "doctor", "--offline"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	var report doctor.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("stdout is not one JSON document: %v output=%q", err, stdout.String())
	}
	if !report.Healthy() || len(report.Checks) != 1 || report.Checks[0].Name != "configuration" {
		t.Fatalf("report=%#v", report)
	}
}

func TestDoctorRejectsConflictingModesBeforeIO(t *testing.T) {
	command := NewRootCommand(VersionInfo{})
	command.SetArgs([]string{"doctor", "--offline", "--ready-url", "http://127.0.0.1/readyz"})
	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "cannot be used together") {
		t.Fatalf("error=%v", err)
	}
}

func TestStartCommandReportsConfigErrorBeforeOpeningDatabase(t *testing.T) {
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
