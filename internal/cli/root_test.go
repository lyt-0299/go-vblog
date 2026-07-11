package cli

import (
	"bytes"
	"strings"
	"testing"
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

func TestDoctorReportsConfigFailure(t *testing.T) {
	command := NewRootCommand(VersionInfo{})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"doctor", "--config", "testdata/missing.json"})

	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "doctor checks failed") {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(output.String(), `"name": "config"`) || !strings.Contains(output.String(), `"ok": false`) {
		t.Fatalf("doctor output = %s", output.String())
	}
}
