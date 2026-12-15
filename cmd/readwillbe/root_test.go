package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/afero"
)

func TestConfigCommandPrintsMergedConfig(t *testing.T) {
	t.Setenv("READWILLBE_DB_PATH", "/data/rwb.db")
	cmd := newRootCmd(afero.NewMemMapFs())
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
	cmd := newRootCmd(afero.NewMemMapFs())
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

func TestRootLeavesErrorReportingToMain(t *testing.T) {
	cmd := newRootCmd(afero.NewMemMapFs())
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--log-level", "bogus"})

	if err := cmd.Execute(); err == nil {
		t.Fatal("Execute with an invalid log level returned nil, want error")
	}
	if out.Len() != 0 {
		t.Errorf("cobra printed %q, want nothing (main prints the error once)", out.String())
	}
}
