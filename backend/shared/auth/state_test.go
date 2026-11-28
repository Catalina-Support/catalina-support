package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// The test secret, long and different from anyone else's.
const secretOfTest = "un-secreto-de-pruebas-largo-y-aburrido"

// A `state` that has just been issued is valid, and each one works only once because every one is different.
func TestStateRoundTrip(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)

	uno, err := SignState(secretOfTest, now)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}
	other, _ := SignState(secretOfTest, now)

	if uno == other {
		t.Fatal("dos states seguidos no pueden ser iguales")
	}
	if err := VerifyState(secretOfTest, uno, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("debería valer: %v", err)
	}
	if err := VerifyState(secretOfTest, other, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("debería valer: %v", err)
	}
}

// **At five minutes and one second it is no longer valid.** It is the only thing that prevents an old
// callback from still working, because there is no table of pending states (docs/modules/auth.md, section 5.3).
func TestStateExpires(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	state, _ := SignState(secretOfTest, now)

	if err := VerifyState(secretOfTest, state, now.Add(StateDuration)); err != nil {
		t.Fatalf("justo en el límite todavía debería valer: %v", err)
	}
	if err := VerifyState(secretOfTest, state, now.Add(StateDuration+time.Second)); !errors.Is(err, ErrStateExpired) {
		t.Fatalf("se esperaba ErrStateExpired y llegó %v", err)
	}
}

// A `state` from another secret, one with a tampered signature and an invented one are not valid: that is
// what prevents someone from forging the callback.
func TestStateForged(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	state, _ := SignState(secretOfTest, now)

	if err := VerifyState("otro-secreto-distinto", state, now); !errors.Is(err, ErrStateInvalid) {
		t.Fatalf("con otro secreto se esperaba ErrStateInvalid y llegó %v", err)
	}

	partes := strings.Split(state, ".")
	partes[2] = strings.Repeat("A", len(partes[2]))
	if err := VerifyState(secretOfTest, strings.Join(partes, "."), now); !errors.Is(err, ErrStateInvalid) {
		t.Fatalf("con la firma retocada se esperaba ErrStateInvalid y llegó %v", err)
	}

	// And if the expiration is stretched by changing the date, the signature no longer matches: that is why
	// the date is inside what is signed.
	partes = strings.Split(state, ".")
	partes[1] = "0"
	if err := VerifyState(secretOfTest, strings.Join(partes, "."), now); !errors.Is(err, ErrStateInvalid) {
		t.Fatalf("con la fecha cambiada se esperaba ErrStateInvalid y llegó %v", err)
	}

	for _, inventado := range []string{"", "loquesea", "a.b", "a.b.c.d", ".."} {
		if err := VerifyState(secretOfTest, inventado, now); err == nil {
			t.Fatalf("%q no debería valer como state", inventado)
		}
	}
}

// A `state` issued in the future is not valid: either the clock is wrong or someone is trying to stretch
// the expiration. With a one-minute margin for clock skew between servers.
func TestStateFromFuture(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)

	insideOfARato, _ := SignState(secretOfTest, now.Add(30*time.Second))
	if err := VerifyState(secretOfTest, insideOfARato, now); err != nil {
		t.Fatalf("medio minuto de desajuste debería tolerarse: %v", err)
	}

	mañana, _ := SignState(secretOfTest, now.Add(24*time.Hour))
	if err := VerifyState(secretOfTest, mañana, now); !errors.Is(err, ErrStateInvalid) {
		t.Fatalf("se esperaba ErrStateInvalid y llegó %v", err)
	}
}

// Without a secret nothing is signed or checked: it is the same net that protects the session token.
func TestStateWithoutSecret(t *testing.T) {
	if _, err := SignState("  ", time.Now()); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("se esperaba ErrNoSecret y llegó %v", err)
	}
	if err := VerifyState("", "a.b.c", time.Now()); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("se esperaba ErrNoSecret y llegó %v", err)
	}
}
