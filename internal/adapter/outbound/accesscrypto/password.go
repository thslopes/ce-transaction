package accesscrypto

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strings"
)

const (
	passwordHashFormat = "pbkdf2-sha256:600000"
	passwordIterations = 600_000
	passwordSaltSize   = 16
)

func derivePasswordKey(password string, salt []byte) []byte {
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, sha256.Size)
	if err != nil {
		// The hash, salt size, iteration count and output length are fixed and valid.
		panic(err)
	}
	return key
}

type Passwords struct{}

func (Passwords) Hash(password string) string {
	salt := make([]byte, passwordSaltSize)
	rand.Read(salt)
	return passwordHashFormat + "$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(derivePasswordKey(password, salt))
}

func (Passwords) VerifyUnknown(password string) {
	// Apply the same derivation cost for unknown accounts.
	derivePasswordKey(password, make([]byte, passwordSaltSize))
}

func (Passwords) Verify(stored, password string) bool {
	format, rest, ok := strings.Cut(stored, "$")
	if !ok || format != passwordHashFormat {
		return false
	}
	saltText, keyText, ok := strings.Cut(rest, "$")
	if !ok {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltText)
	key, keyErr := base64.RawStdEncoding.DecodeString(keyText)
	if saltErr != nil || len(salt) != passwordSaltSize || keyErr != nil || len(key) != sha256.Size {
		return false
	}
	return subtle.ConstantTimeCompare(key, derivePasswordKey(password, salt)) == 1
}
