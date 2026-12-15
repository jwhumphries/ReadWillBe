package auth

import (
	"strings"
	"testing"

	"github.com/alexedwards/argon2id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cheapHasher() *Hasher {
	return NewHasher(&argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
}

func TestHasherRoundTrip(t *testing.T) {
	h := cheapHasher()
	hash, err := h.Hash("correct horse battery")
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(hash, "$argon2id$"))
	assert.True(t, h.Verify("correct horse battery", hash))
	assert.False(t, h.Verify("wrong", hash))
}

func TestVerifyRejectsNonArgonHash(t *testing.T) {
	bcryptHash := "$2a$12$LQv3c1yqBWVHxkd0LHAkCOYz6TtxMQJqhN8/X4.qfTJ.l5NmY8S2e"
	h := cheapHasher()
	assert.False(t, h.Verify("anything", bcryptHash))
	assert.NotEmpty(t, h.dummyHash, "a legacy hash still pays for an argon2id verify")
	assert.False(t, cheapHasher().Verify("anything", ""))
}

func TestVerifyUsesParamsFromHash(t *testing.T) {
	hash, err := cheapHasher().Hash("pw")
	require.NoError(t, err)
	assert.True(t, NewDefaultHasher().Verify("pw", hash))
}

func TestBurnVerifyDoesNotPanic(t *testing.T) {
	h := cheapHasher()
	assert.NotPanics(t, func() {
		h.BurnVerify("x")
		h.BurnVerify("y")
	})
}

func TestNewTokenIsRandomAndHashable(t *testing.T) {
	a, b := NewToken(), NewToken()
	assert.NotEqual(t, a, b)
	assert.Len(t, a, 43)
	assert.Equal(t, HashToken(a), HashToken(a))
	assert.NotEqual(t, HashToken(a), HashToken(b))
	assert.Len(t, HashToken(a), 64)
}
