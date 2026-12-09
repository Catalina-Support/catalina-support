package services

import (
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// The two failures that asking the directory can have, and which **are not the same as a wrong
// password** (docs/modules/auth.md, sections 5.2 and 10).
var (
	// ErrDirectoryUnavailable: the directory does not respond. It is a 503, because the failure is
	// the server's and not the writer's.
	ErrDirectoryUnavailable = errors.New("auth.directory.unavailable")
	// ErrDirectoryRejected: the directory rejected those credentials.
	ErrDirectoryRejected = errors.New("auth.directory.rejected")
)

// Directorio is the AD path: validating a person against the organization directory.
//
// It is an interface so that the `auth` service can be tested without a real directory, and `LDAP`
// implements it.
type Directorio interface {
	// Login looks up the person and **validates their password against the directory**. If they are
	// not there or the password is not valid, it returns `ErrDirectoryRejected`.
	Login(email, password string) (auth.DirectoryAccount, error)
	// Knows says whether the directory still knows someone with that email. `users` uses it to
	// reactivate an AD account, and it is asked the same way as signing in: the same service account
	// and the same filter (docs/modules/users.md, section 5, point 4).
	Knows(email string) (bool, error)
}

// LDAP talks to the directory over LDAP.
//
// **It validates with a service account**, and not by building the full name by hand: in a real
// directory the organizational units do not follow a predictable pattern, and assembling the DN
// fails the day someone changes department (docs/modules/auth.md, section 5.2).
type LDAP struct {
	cfg config.Directory
	// timeout bounds how long the directory is waited for: without it, a directory that does not
	// respond leaves whoever is trying to sign in staring at a screen that says nothing.
	timeout time.Duration
}

// NewLDAP builds the directory client.
func NewLDAP(cfg config.Directory) *LDAP {
	return &LDAP{cfg: cfg, timeout: 8 * time.Second}
}

// Login looks up the person by email, validates their password and returns their data.
func (l *LDAP) Login(email, password string) (auth.DirectoryAccount, error) {
	if !l.cfg.Configured() {
		return auth.DirectoryAccount{}, ErrDirectoryUnavailable
	}

	conexion, err := l.connect()
	if err != nil {
		return auth.DirectoryAccount{}, err
	}
	defer conexion.Close()

	// 1. The person is looked up **with the service account**.
	input, err := l.searchUno(conexion, email)
	if err != nil {
		return auth.DirectoryAccount{}, err
	}
	if input == nil {
		// Not in the directory: to whoever is trying, it is the same as a wrong password.
		return auth.DirectoryAccount{}, ErrDirectoryRejected
	}

	// 2. It connects **with their credentials**. That attempt is the validation: if the directory
	// accepts it, they are who they say they are.
	if err := l.validate(input.DN, password); err != nil {
		return auth.DirectoryAccount{}, err
	}

	data := l.account(input)

	// Without an email there is no account: the email is the person identifier in this product.
	if strings.TrimSpace(data.Email) == "" {
		data.Email = email
	}
	// And without a directory identifier either: it is what rules when someone changes email. The DN
	// is used, which is unique in a directory.
	if strings.TrimSpace(data.ExternalID) == "" {
		data.ExternalID = input.DN
	}

	return data, nil
}

// Knows says whether the directory still knows someone with that email.
//
// It is what `users` needs to reactivate a directory account: **giving access back to someone who is
// no longer there would be giving back access they cannot use**, because their password is from
// there and without appearing in the directory they could not sign in
// (docs/modules/users.md, section 5, point 4).
//
// It is searched with **the same service account and the same filter** used to sign in, on purpose:
// the question "are they still there?" has to be answered the same way as "can they sign in?".
func (l *LDAP) Knows(email string) (bool, error) {
	if !l.cfg.Configured() {
		return false, ErrDirectoryUnavailable
	}

	conexion, err := l.connect()
	if err != nil {
		return false, err
	}
	defer conexion.Close()

	input, err := l.searchUno(conexion, email)
	if err != nil {
		return false, err
	}

	return input != nil, nil
}

// Probe tests the configuration **without saving it and without knowing anything about anyone**: it
// opens the connection with the service account and closes it. It is what the "Test connection"
// button in Settings does, and it answers what needs to be known before saving: that the directory is
// where it says and that the service account can sign in.
func (l *LDAP) Probe() error {
	if !l.cfg.Configured() {
		return ErrDirectoryUnavailable
	}

	conexion, err := l.connect()
	if err != nil {
		return err
	}

	return conexion.Close()
}

// conectar opens the connection with the service account.
func (l *LDAP) connect() (*ldap.Conn, error) {
	address := l.cfg.Host + ":" + l.cfg.Port

	var (
		conexion *ldap.Conn
		err      error
	)

	if l.cfg.UseTLS {
		conexion, err = ldap.DialURL("ldaps://"+address, ldap.DialWithTLSConfig(&tls.Config{
			ServerName: l.cfg.Host,
			MinVersion: tls.VersionTLS12,
		}))
	} else {
		conexion, err = ldap.DialURL("ldap://" + address)
	}
	if err != nil {
		return nil, ErrDirectoryUnavailable
	}

	conexion.SetTimeout(l.timeout)

	if l.cfg.BindDN != "" {
		if err := conexion.Bind(l.cfg.BindDN, l.cfg.BindPass); err != nil {
			// The service account is not valid: it is a configuration failure, and the one who sees
			// it is an administrator. It is reported as "the directory does not respond" so as not
			// to tell whoever is trying to sign in something they cannot fix.
			conexion.Close()
			return nil, ErrDirectoryUnavailable
		}
	}

	return conexion, nil
}

// buscar finds the person by email with the configured filter.
func (l *LDAP) searchUno(conexion *ldap.Conn, identificador string) (*ldap.Entry, error) {
	inputs, err := l.search(conexion, identificador, false, 1)
	if err != nil || len(inputs) == 0 {
		return nil, err
	}
	return inputs[0], nil
}

// Search looks up people for account management. Partial adds wildcards after escaping the text; the
// limit keeps the endpoint from turning into a directory dump.
func (l *LDAP) Search(query string, partial bool, limit int) ([]auth.DirectoryAccount, error) {
	if !l.cfg.Configured() {
		return nil, ErrDirectoryUnavailable
	}
	conexion, err := l.connect()
	if err != nil {
		return nil, err
	}
	defer conexion.Close()
	inputs, err := l.search(conexion, query, partial, limit)
	if err != nil {
		return nil, err
	}
	accounts := make([]auth.DirectoryAccount, 0, len(inputs))
	for _, input := range inputs {
		accounts = append(accounts, l.account(input))
	}
	return accounts, nil
}

func (l *LDAP) search(conexion *ldap.Conn, identificador string, partial bool, limit int) ([]*ldap.Entry, error) {
	filter, user := l.filterOfSearch(identificador, partial)

	peticion := ldap.NewSearchRequest(
		l.cfg.SearchBase,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		limit,
		int(l.timeout.Seconds()),
		false,
		filter,
		[]string{user, l.cfg.AttrEmail, l.cfg.AttrName, l.cfg.AttrLastName, l.cfg.AttrID, "userAccountControl"},
		nil,
	)

	result, err := conexion.Search(peticion)
	if err != nil {
		return nil, ErrDirectoryUnavailable
	}
	if len(result.Entries) == 0 {
		return []*ldap.Entry{}, nil
	}

	return result.Entries, nil
}

func (l *LDAP) filterOfSearch(identificador string, partial bool) (string, string) {
	value := ldap.EscapeFilter(strings.TrimSpace(identificador))
	if partial {
		value = "*" + value + "*"
	}
	base := strings.TrimSpace(l.cfg.UserFilter)
	if base == "" {
		base = "(objectClass=person)"
	}
	user := l.cfg.AttrUsername
	if user == "" {
		user = "sAMAccountName"
	}
	filter := fmt.Sprintf("(&%s(|(%s=%s)(%s=%s)))", base, user, value, l.cfg.AttrEmail, value)
	return filter, user
}

func (l *LDAP) account(input *ldap.Entry) auth.DirectoryAccount {
	user := l.cfg.AttrUsername
	if user == "" {
		user = "sAMAccountName"
	}
	externalID := primerValue(input, l.cfg.AttrID)
	if strings.EqualFold(l.cfg.AttrID, "objectGUID") {
		externalID = guidCanonical(input.GetRawAttributeValue(l.cfg.AttrID))
	}
	if externalID == "" {
		externalID = input.DN
	}
	account := auth.DirectoryAccount{Origin: auth.OriginAD, ExternalID: externalID,
		Username: primerValue(input, user), Email: primerValue(input, l.cfg.AttrEmail),
		Name: primerValue(input, l.cfg.AttrName), LastName: primerValue(input, l.cfg.AttrLastName)}
	if raw := primerValue(input, "userAccountControl"); raw != "" {
		if flags, err := strconv.Atoi(raw); err == nil {
			active := flags&2 == 0
			account.Active = &active
		}
	}
	return account
}

func guidCanonical(raw []byte) string {
	if len(raw) != 16 {
		return ""
	}
	b := []byte{raw[3], raw[2], raw[1], raw[0], raw[5], raw[4], raw[7], raw[6], raw[8], raw[9], raw[10], raw[11], raw[12], raw[13], raw[14], raw[15]}
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// validar tests the person's credentials against the directory.
func (l *LDAP) validate(dn, password string) error {
	if strings.TrimSpace(password) == "" {
		return ErrDirectoryRejected
	}

	conexion, err := l.connect()
	if err != nil {
		return err
	}
	defer conexion.Close()

	if err := conexion.Bind(dn, password); err != nil {
		// The directory does not accept it: it is the same as a wrong password.
		return ErrDirectoryRejected
	}

	return nil
}

// primerValor returns the first value of that attribute, or nothing.
func primerValue(input *ldap.Entry, atributo string) string {
	if atributo == "" {
		return ""
	}

	return strings.TrimSpace(input.GetAttributeValue(atributo))
}
