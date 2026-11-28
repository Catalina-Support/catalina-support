package auth

import (
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// SessionDuration is how long the session token lasts: 10 hours, without sliding renewal. The `exp`
// is set when signing and is not touched (docs/modules/auth.md, section 3).
//
// It is hours and not days on purpose: since there is no session table, an issued token cannot be
// revoked, so its expiration is the only door that closes by itself.
const SessionDuration = 10 * time.Hour

// The two reasons a token is not valid. They are kept separate because the frontend does the same with
// both —delete the token and go to the entry screen— but the log does want to distinguish them.
var (
	ErrTokenInvalid = errors.New("el token de sesión no vale")
	ErrTokenExpired = errors.New("el token de sesión ha caducado")
)

// ErrNoSecret warns that there is no secret to sign with: in production the backend does not start
// without `TOKEN_SECRET`, and this is the net that stops it.
var ErrNoSecret = errors.New("falta TOKEN_SECRET")

// TokenManager signs and validates session tokens.
type TokenManager struct {
	secret []byte
}

// NewTokenManager builds the signer with the configured secret.
func NewTokenManager(secret string) (*TokenManager, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, ErrNoSecret
	}
	return &TokenManager{secret: []byte(secret)}, nil
}

// Sign issues a token for that account. The `sub` is the account identifier, or `admin` for the
// factory account. Neither the role nor the name is included: they are read from the account on every
// request, and including them here would store a copy that ages.
func (m *TokenManager) Sign(subject string, issuedAt time.Time) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   subject,
		IssuedAt:  jwt.NewNumericDate(issuedAt),
		ExpiresAt: jwt.NewNumericDate(issuedAt.Add(SessionDuration)),
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Verify checks the signature and the date, and returns the `sub`.
//
// `now` is received instead of being read here so tests can place themselves in the
// future without sleeping.
func (m *TokenManager) Verify(token string, now time.Time) (string, error) {
	claims := &jwt.RegisteredClaims{}

	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return m.secret, nil
	},
		// HS256 only: without this, a token could declare "alg: none" or ask for another signature and slip through.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return "", ErrTokenExpired
		}
		return "", ErrTokenInvalid
	}

	if claims.Subject == "" {
		return "", ErrTokenInvalid
	}

	return claims.Subject, nil
}

// BearerToken extracts the token from the `Authorization` header. The second value reports whether
// there was one with the expected shape; the middleware does not distinguish that case from an invalid
// token, because the response is the same.
func BearerToken(header string) (string, bool) {
	const prefix = "Bearer "

	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}

	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return "", false
	}

	return token, true
}

// SameSecret compares two secrets in constant time.
//
// It is used with the factory password: there is no hash to compare —the environment variable is the
// source of truth— so the comparison is done here, without the response time revealing how many
// leading characters matched (docs/modules/auth.md, section 4).
//
// Two empty secrets do **not** match: `ConstantTimeCompare` treats two empty slices as equal, and
// that would turn an unset variable into an open door.
func SameSecret(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
