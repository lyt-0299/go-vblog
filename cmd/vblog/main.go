package main

import (
	"fmt"
	"os"

	"vblog-stage1-book-api/internal/cli"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

func main() {
	command := cli.NewRootCommand(cli.VersionInfo{
		Version:   version,
		Commit:    commit,
		BuildTime: buildTime,
	})
	if err := command.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
