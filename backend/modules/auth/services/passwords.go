package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Passwords: policy and hashing (docs/modules/auth.md, section 4).
const (
	// PasswordMinLength is the only rule of the policy, besides existing: **minimum 8 characters**,
	// with no expiry and no security questions. Every added rule makes the password people end up
	// choosing worse, and in an internal help desk the password is not what protects the system: what
	// protects it is who has an account (docs/users-and-permissions.md, section 7, decision of the
	// person in charge, 2026-09-25, who lowered the minimum from 12 to 8).
	PasswordMinLength = 8

	// bcryptCost is 12: the reasonable minimum today for brute-force password guessing to be
	// expensive.
	bcryptCost = 12
)

// ErrPasswordTooShort is returned when the password does not reach the minimum.
var ErrPasswordTooShort = errors.New("auth.password.tooShort")

// ErrPasswordWrong is returned when the current password is not the one that was written.
var ErrPasswordWrong = errors.New("auth.password.wrong")

// ErrPasswordNotLocal is returned when trying to change the password of a directory account: its
// password is not here.
var ErrPasswordNotLocal = errors.New("auth.password.notLocal")

// HashPassword hashes a password with bcrypt.
//
// A plaintext password is never stored or logged: not in the log, not in an email, not in an error
// response.
func HashPassword(password string) (string, error) {
	if len([]rune(password)) < PasswordMinLength {
		return "", ErrPasswordTooShort
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}

// PasswordMatches says whether that password is the one for that hash.
//
// Runas are counted rather than bytes when measuring: "contraseñá" has 8 characters even though it
// takes more, and counting bytes would be an invisible rule that cannot be explained on the screen.
func PasswordMatches(hash, password string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// newToken generates the token of a link: 32 random bytes in base64url.
//
// It is not signed and not derived from anything: it lives in a table, so it is not needed
// (docs/modules/auth.md, section 2).
func newToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// hashToken computes the token hash, which is the only thing that is stored.
//
// If someone reads the database they cannot reconstruct any link, and checking what arrives is as
// simple as computing its hash and looking it up.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// TokenIsWellFormed avoids going to the database with just anything: a valid token is 43 base64url
// characters. The shape is checked before computing its hash, not for security —looking it up by
// hash already provides that— but to avoid doing useless work with garbage.
func TokenIsWellFormed(token string) bool {
	token = strings.TrimSpace(token)
	if len(token) != 43 {
		return false
	}

	_, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil
}
