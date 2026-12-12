package account

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	passwordTime    = 1
	passwordMemory  = 64 * 1024
	passwordThreads = 4
	passwordBytes   = 32
	saltBytes       = 16
	passwordPrefix  = "$argon2id$v=19$m=65536,t=1,p=4$"
)

func HashPassword(password string) string {
	salt := make([]byte, saltBytes)
	rand.Read(salt)
	key := passwordKey(password, salt)
	return passwordPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

func passwordKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, passwordTime, passwordMemory, passwordThreads, passwordBytes)
}

func PasswordMatches(password, hash string) bool {
	encoded, valid := strings.CutPrefix(hash, passwordPrefix)
	saltPart, keyPart, found := strings.Cut(encoded, "$")
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltPart)
	key, keyErr := base64.RawStdEncoding.DecodeString(keyPart)
	if !valid || !found || saltErr != nil || keyErr != nil || len(salt) != saltBytes || len(key) != passwordBytes {
		// Для неизвестной учетной записи проверка также требует вычисления Argon2id.
		passwordKey(password, make([]byte, saltBytes))
		return false
	}
	return subtle.ConstantTimeCompare(passwordKey(password, salt), key) == 1
}
