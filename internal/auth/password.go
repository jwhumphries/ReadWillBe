// Package auth holds authentication primitives: password hashing and
// session tokens.
package auth

import (
	"fmt"
	"sync"

	"github.com/alexedwards/argon2id"
)

// Hasher hashes and verifies passwords with argon2id. Verification reads the
// parameters from the stored hash, so the params only govern new hashes.
type Hasher struct {
	params *argon2id.Params

	dummyOnce sync.Once
	dummyHash string
}

// NewHasher returns a Hasher that creates hashes with params.
func NewHasher(params *argon2id.Params) *Hasher {
	return &Hasher{params: params}
}

// NewDefaultHasher returns a Hasher using argon2id's recommended parameters.
func NewDefaultHasher() *Hasher {
	return NewHasher(argon2id.DefaultParams)
}

// Hash returns the encoded argon2id hash of password.
func (h *Hasher) Hash(password string) (string, error) {
	hash, err := argon2id.CreateHash(password, h.params)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return hash, nil
}

// Verify reports whether password matches the encoded hash. A hash that is not
// argon2id (e.g. a legacy bcrypt hash) still costs one argon2id verification,
// so sign-in timing does not reveal which accounts hold one.
func (h *Hasher) Verify(password, hash string) bool {
	match, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil {
		h.BurnVerify(password)
		return false
	}
	return match
}

// BurnVerify spends the cost of one verification without a real hash, so a
// login for an unknown account takes as long as a wrong password.
func (h *Hasher) BurnVerify(password string) {
	h.dummyOnce.Do(func() {
		hash, err := h.Hash(NewToken())
		if err != nil {
			panic(err)
		}
		h.dummyHash = hash
	})
	_, _ = argon2id.ComparePasswordAndHash(password, h.dummyHash)
}
