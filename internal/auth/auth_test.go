package auth

import (
	"strings"
	"testing"

	"github.com/alexedwards/argon2id"
)

func cheapHasher() *Hasher {
	return NewHasher(&argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
}

func TestHasherRoundTrip(t *testing.T) {
	h := cheapHasher()
	hash, err := h.Hash("correct horse battery")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Errorf("hash = %q, want an $argon2id$ prefix", hash)
	}
	if !h.Verify("correct horse battery", hash) {
		t.Error("Verify(correct password) = false, want true")
	}
	if h.Verify("wrong", hash) {
		t.Error("Verify(wrong password) = true, want false")
	}
}

func TestVerifyRejectsNonArgonHash(t *testing.T) {
	bcryptHash := "$2a$12$LQv3c1yqBWVHxkd0LHAkCOYz6TtxMQJqhN8/X4.qfTJ.l5NmY8S2e"
	h := cheapHasher()
	if h.Verify("anything", bcryptHash) {
		t.Error("Verify(bcrypt hash) = true, want false")
	}
	if h.dummyHash == "" {
		t.Error("a legacy hash still pays for an argon2id verify: dummyHash is empty")
	}
	if cheapHasher().Verify("anything", "") {
		t.Error("Verify(empty hash) = true, want false")
	}
}

func TestVerifyUsesParamsFromHash(t *testing.T) {
	hash, err := cheapHasher().Hash("pw")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !NewDefaultHasher().Verify("pw", hash) {
		t.Error("default hasher did not verify a hash made with other params")
	}
}

func TestBurnVerifyDoesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("BurnVerify panicked: %v", r)
		}
	}()
	h := cheapHasher()
	h.BurnVerify("x")
	h.BurnVerify("y")
}

func TestNewTokenIsRandomAndHashable(t *testing.T) {
	a, b := NewToken(), NewToken()
	if a == b {
		t.Errorf("two tokens are equal: %q", a)
	}
	if len(a) != 43 {
		t.Errorf("len(token) = %d, want 43", len(a))
	}
	if first, second := HashToken(a), HashToken(a); first != second {
		t.Errorf("HashToken is not deterministic: %q then %q", first, second)
	}
	if HashToken(a) == HashToken(b) {
		t.Error("different tokens hash to the same value")
	}
	if got := len(HashToken(a)); got != 64 {
		t.Errorf("len(HashToken) = %d, want 64", got)
	}
}
