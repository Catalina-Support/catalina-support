package auth

// The installation entry methods. **One at a time**: the one that is set is the only one
// offered, and the other two remain disabled (docs/modules/settings.md, section 5.8).
//
// They live here, in `shared`, for the same reason as the origins: `settings` uses them to save and
// validate them and `auth` uses them to sign in, and neither can import the other. They are **a
// closed value that travels**, not a loose string.
const (
	// MethodLocal is the factory one: accounts live in the database and email plus password are used to sign in.
	MethodLocal = "local"
	// MethodAD delegates to the organization directory: the password is the company one.
	MethodAD = "ad"
	// MethodKeycloak delegates to Keycloak: sign-in happens on its screen, and here there is no password
	// to compare.
	MethodKeycloak = "keycloak"
)

// Methods returns the three methods, to validate what comes from outside.
func Methods() []string { return []string{MethodLocal, MethodAD, MethodKeycloak} }

// MethodIsValid reports whether the method is one of the three.
func MethodIsValid(method string) bool {
	for _, known := range Methods() {
		if method == known {
			return true
		}
	}

	return false
}
