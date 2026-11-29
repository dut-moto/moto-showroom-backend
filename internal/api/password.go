package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const (
	passwordMemory     = 19 * 1024
	passwordIterations = 2
	passwordThreads    = 1
	passwordSaltSize   = 16
	passwordKeySize    = 32
	passwordPrefix     = "$argon2id$v=19$m=19456,t=2,p=1$"
	// Well-formed dummy data for password checks when an account has no hash.
	passwordFallbackHash = passwordPrefix + "AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

func hashPassword(password string) string {
	var salt [passwordSaltSize]byte
	rand.Read(salt[:])
	key := argon2.IDKey([]byte(password), salt[:], passwordIterations, passwordMemory, passwordThreads, passwordKeySize)
	return passwordPrefix + base64.RawStdEncoding.EncodeToString(salt[:]) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

func matchesPassword(hash, password string) bool {
	encoded, ok := strings.CutPrefix(hash, passwordPrefix)
	if !ok {
		// Old bcrypt hashes only represent the original password's first 72 bytes.
		return len(password) <= 72 && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	}
	saltString, keyString, ok := strings.Cut(encoded, "$")
	if !ok {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltString)
	key, keyErr := base64.RawStdEncoding.DecodeString(keyString)
	if saltErr != nil || keyErr != nil || len(salt) != passwordSaltSize || len(key) != passwordKeySize {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, passwordIterations, passwordMemory, passwordThreads, passwordKeySize)
	return subtle.ConstantTimeCompare(actual, key) == 1
}
