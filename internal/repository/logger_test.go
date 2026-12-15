package repository

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFailedQueriesAreLoggedWithoutParameters(t *testing.T) {
	var buf bytes.Buffer
	repo, err := Open(":memory:", slog.New(slog.NewTextHandler(&buf, nil)))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, repo.Close()) })
	buf.Reset()

	_, err = repo.UserByEmail(t.Context(), "secret@example.com")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.Empty(t, buf.String(), "a missing row is not logged")

	require.Error(t, repo.db.Exec("SELECT * FROM no_such_table WHERE id = ?", "secret-value").Error)
	assert.Contains(t, buf.String(), "level=WARN")
	assert.Contains(t, buf.String(), "no_such_table")
	assert.NotContains(t, buf.String(), "secret-value", "query parameters stay out of the log")
}
