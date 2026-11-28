package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

// StateDuration is how long the OIDC `state` lasts: five minutes.
//
// It is the time given to someone to authenticate in Keycloak and come back. Not a second more: the
// `state` is not stored anywhere —there are no cookies and no table— so **its expiration is the
// only thing that prevents an old callback from still being valid** (docs/modules/auth.md, section 5.3).
const StateDuration = 5 * time.Minute

// The two reasons a `state` is not valid. The frontend treats them the same —sign-in did not happen and
// it says so—, but the log distinguishes them: one is an attempt to sneak in and the other, someone who
// took too long.
var (
	ErrStateInvalid = errors.New("el state no está firmado por nosotros")
	ErrStateExpired = errors.New("el state ha caducado")
)

// SignState mints a `state`: a random value, the moment it was issued and its signature.
//
// **It is signed with `TOKEN_SECRET` and stored nowhere.** That is what allows checking on the
// callback that this installation started the sign-in and that not too much time has passed, without cookies
// and without a table of pending states.
//
// The random value is used for nothing else: it exists so that **two consecutive `state` values are never
// equal**, which is what prevents reusing someone else's.
func SignState(secret string, now time.Time) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", ErrNoSecret
	}

	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}

	// The body is in the clear —it carries the moment it was issued, which has to be readable— and what
	// makes it valid is the signature next to it.
	emitido := strconv.FormatInt(now.Unix(), 10)
	body := base64.RawURLEncoding.EncodeToString(nonce) + "." + emitido

	return body + "." + signatureOfState(secret, body), nil
}

// VerifyState checks a `state` coming back: that we signed it and that it has not expired.
//
// `now` is received instead of being read here so tests can place themselves in the
// future without sleeping.
func VerifyState(secret, value string, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return ErrNoSecret
	}

	partes := strings.Split(value, ".")
	if len(partes) != 3 {
		return ErrStateInvalid
	}

	body := partes[0] + "." + partes[1]
	// In constant time: comparing with `==` allows measuring the signature character by character.
	if !hmac.Equal([]byte(partes[2]), []byte(signatureOfState(secret, body))) {
		return ErrStateInvalid
	}

	emitido, err := strconv.ParseInt(partes[1], 10, 64)
	if err != nil {
		return ErrStateInvalid
	}

	momento := time.Unix(emitido, 0)
	if now.Sub(momento) > StateDuration {
		return ErrStateExpired
	}
	// A `state` issued in the future is not valid either: either the clock of whoever minted it is wrong, or someone
	// is trying to stretch the expiration. With a one-minute margin for clock skew.
	if momento.After(now.Add(time.Minute)) {
		return ErrStateInvalid
	}

	return nil
}

// signatureOfState is the HMAC of the body with the installation secret, in base64url.
func signatureOfState(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))

	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
