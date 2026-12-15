package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestConfigCommandPrintsMergedConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("READWILLBE_DB_PATH", "/data/rwb.db")
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"config", "--port", "9000"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("config: %v", err)
	}

	for _, want := range []string{"port:         :9000", "db_path:      /data/rwb.db"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

func TestVersionCommand(t *testing.T) {
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("version: %v", err)
	}
	if !strings.HasPrefix(out.String(), "ReadWillBe ") {
		t.Fatalf("output = %q, want ReadWillBe <version>", out.String())
	}
}
