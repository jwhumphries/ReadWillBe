package repository

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestFailedQueriesAreLoggedWithoutParameters(t *testing.T) {
	var buf bytes.Buffer
	repo, err := Open(":memory:", slog.New(slog.NewTextHandler(&buf, nil)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	buf.Reset()

	_, err = repo.UserByEmail(t.Context(), "secret@example.com")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByEmail error = %v, want ErrNotFound", err)
	}
	if buf.String() != "" {
		t.Errorf("a missing row is not logged, got %q", buf.String())
	}

	if err := repo.db.Exec("SELECT * FROM no_such_table WHERE id = ?", "secret-value").Error; err == nil {
		t.Fatal("query on a missing table succeeded, want an error")
	}
	for _, want := range []string{"level=WARN", "no_such_table"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log = %q, want it to contain %q", buf.String(), want)
		}
	}
	if strings.Contains(buf.String(), "secret-value") {
		t.Errorf("query parameters stay out of the log, got %q", buf.String())
	}
}
