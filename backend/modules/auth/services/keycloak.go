package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// Keycloak is the OIDC path: signing in with the organization account through Keycloak.
//
// The declaration lives in the consumer —here— and is implemented by whoever talks to Keycloak, as
// with the directory: that way the service can be tested with a double and nobody imports anybody
// (docs/architecture.md, section 4).
type Keycloak interface {
	// Configured says whether there is a Keycloak to go to.
	Configured() bool
	// AuthURL builds the address the browser is sent to, with its `state`.
	AuthURL(state string) (string, error)
	// Exchange redeems the return code and returns the person, already as a directory account.
	Exchange(code string) (auth.DirectoryAccount, error)
	// FindUser checks whether the email exists in the realm and returns its enabled state.
	FindUser(email string) (auth.DirectoryAccount, bool, error)
	// SearchUsers searches the realm by name, username or email. It is read-only.
	SearchUsers(query string, limit int) ([]auth.DirectoryAccount, error)
}

// The two failures of the OIDC path. They are separated because they are answered differently: one is
// "the sign-in could not be completed" and the other is "Keycloak does not respond", which is the
// server's (docs/modules/auth.md, section 10).
var (
	ErrOIDCRejected    = errors.New("keycloak no ha aceptado la vuelta")
	ErrOIDCUnavailable = errors.New("keycloak no responde")
	// ErrOIDCNoEmail: the directory account brings no email, and without an email there is no account
	// here: the email is what is used to sign in and to identify tickets.
	ErrOIDCNoEmail = errors.New("la cuenta de keycloak no tiene correo")
	// ErrOIDCNotConfigured: this installation has no Keycloak. The screen does not offer the button,
	// so reaching here means typing the address by hand.
	ErrOIDCNotConfigured = errors.New("esta instalación no tiene keycloak")
	// ErrOIDCUserNotFound: the email is not registered in the realm.
	ErrOIDCUserNotFound = errors.New("la cuenta no existe en Keycloak")
)

// waitTime is how long Keycloak is waited for. Generous for the exchange —it carries a person's
// return— but bounded: without a limit, a hung Keycloak leaves the request hung.
const waitTime = 10 * time.Second

// OIDC talks to Keycloak with what the standard library provides: discovery, code exchange and
// reading the person. **No dependency is added** for this.
type OIDC struct {
	cfg    config.OIDC
	client *http.Client

	// The discovery document is requested once and remembered: it changes when the realm changes, and
	// requesting it on every sign-in would be an extra network round trip on the sign-in path.
	mu        sync.Mutex
	discovery *discovery
}

// NewOIDC builds the Keycloak path.
func NewOIDC(cfg config.OIDC) *OIDC {
	return &OIDC{
		cfg:    cfg,
		client: &http.Client{Timeout: waitTime, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

// Configured says whether there is a Keycloak to go to.
func (o *OIDC) Configured() bool { return o.cfg.Configured() }

// Probe tests the configuration **without saving it**: it reads the realm document and checks that it
// says where its login screen is, which is where signing in starts. It is what the "Test connection"
// button in Settings does.
//
// No token is requested and nobody is signed in: what is tested is that the realm is where the
// configuration says and that it says so.
func (o *OIDC) Probe() error {
	if !o.cfg.Configured() {
		return ErrOIDCNotConfigured
	}

	documento, err := o.documento()
	if err != nil {
		return err
	}
	if documento.AuthorizationEndpoint == "" {
		return fmt.Errorf("%w: el reino no dice dónde está su pantalla de entrada", ErrOIDCUnavailable)
	}

	return nil
}

// discovery is what is read from the realm discovery document, reduced to what is used. The public
// issuer identifies the realm; the internal address only decides how to connect.
type discovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
}

// AuthURL builds the Keycloak login screen address.
func (o *OIDC) AuthURL(state string) (string, error) {
	documento, err := o.documento()
	if err != nil {
		return "", err
	}
	if documento.AuthorizationEndpoint == "" {
		return "", fmt.Errorf("%w: el reino no dice dónde está su pantalla de entrada", ErrOIDCUnavailable)
	}

	parametros := url.Values{
		"response_type": {"code"},
		"client_id":     {o.cfg.ClientID},
		"redirect_uri":  {o.cfg.RedirectURI},
		// `openid` is what makes it OIDC; the email and the name are what is read afterwards.
		"scope": {"openid email profile"},
		"state": {state},
	}

	address, err := url.Parse(documento.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("%w: la dirección de entrada del reino no se entiende", ErrOIDCUnavailable)
	}
	address.RawQuery = parametros.Encode()

	return address.String(), nil
}

// Exchange redeems the code for a token and reads who the person is.
func (o *OIDC) Exchange(code string) (auth.DirectoryAccount, error) {
	if strings.TrimSpace(code) == "" {
		// Without a code there is nothing to redeem: it is what arrives when someone cancels on the
		// Keycloak screen, and it is counted as a return that was not completed.
		return auth.DirectoryAccount{}, ErrOIDCRejected
	}

	documento, err := o.documento()
	if err != nil {
		return auth.DirectoryAccount{}, err
	}

	token, err := o.requestToken(documento.TokenEndpoint, code)
	if err != nil {
		return auth.DirectoryAccount{}, err
	}

	return o.readPerson(documento.UserInfoEndpoint, token)
}

// pedirToken performs the code exchange.
func (o *OIDC) requestToken(endpoint, code string) (string, error) {
	if endpoint == "" {
		return "", fmt.Errorf("%w: el reino no dice dónde canjear el código", ErrOIDCUnavailable)
	}

	body := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {o.cfg.RedirectURI},
		"client_id":     {o.cfg.ClientID},
		"client_secret": {o.cfg.ClientSecret},
	}

	peticion, err := http.NewRequest(http.MethodPost, o.internal(endpoint), strings.NewReader(body.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	peticion.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	peticion.Header.Set("Accept", "application/json")

	response, err := o.client.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	defer response.Body.Close()

	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}

	if response.StatusCode != http.StatusOK {
		// A 4xx here is "that code is not valid" —expired, already used or from another
		// installation— and not a Keycloak failure. They are distinguished so it can be said.
		if response.StatusCode >= 400 && response.StatusCode < 500 {
			return "", fmt.Errorf("%w: %s", ErrOIDCRejected, keyOfError(data))
		}
		return "", fmt.Errorf("%w: el canje contestó %d", ErrOIDCUnavailable, response.StatusCode)
	}

	var canje struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(data, &canje); err != nil {
		return "", fmt.Errorf("%w: el canje no devolvió lo que se esperaba", ErrOIDCUnavailable)
	}
	if canje.AccessToken == "" {
		return "", fmt.Errorf("%w: el canje no trajo token de acceso", ErrOIDCUnavailable)
	}

	return canje.AccessToken, nil
}

// leerPersona asks Keycloak who the person who just signed in is.
func (o *OIDC) readPerson(endpoint, token string) (auth.DirectoryAccount, error) {
	if endpoint == "" {
		return auth.DirectoryAccount{}, fmt.Errorf("%w: el reino no dice dónde preguntar quién es", ErrOIDCUnavailable)
	}

	peticion, err := http.NewRequest(http.MethodGet, o.internal(endpoint), nil)
	if err != nil {
		return auth.DirectoryAccount{}, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	peticion.Header.Set("Authorization", "Bearer "+token)
	peticion.Header.Set("Accept", "application/json")

	response, err := o.client.Do(peticion)
	if err != nil {
		return auth.DirectoryAccount{}, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	defer response.Body.Close()

	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return auth.DirectoryAccount{}, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	if response.StatusCode != http.StatusOK {
		if response.StatusCode >= 400 && response.StatusCode < 500 {
			return auth.DirectoryAccount{}, fmt.Errorf("%w: no se pudo leer quién es", ErrOIDCRejected)
		}
		return auth.DirectoryAccount{}, fmt.Errorf("%w: la lectura contestó %d", ErrOIDCUnavailable, response.StatusCode)
	}

	return personOfKeycloak(data)
}

// personOfKeycloak translates what Keycloak returns into the person the rest of the system
// understands.
//
// The keys are the standard OIDC ones: `sub`, `email`, `given_name` and `family_name`. **The `sub`
// rules over the email**, just as the external identifier does in AD: it is what keeps a change of
// email from turning someone into another person (docs/modules/auth.md, section 5.4).
func personOfKeycloak(data []byte) (auth.DirectoryAccount, error) {
	var person struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		GivenName     string `json:"given_name"`
		FamilyName    string `json:"family_name"`
		Name          string `json:"name"`
		PreferredUser string `json:"preferred_username"`
	}
	if err := json.Unmarshal(data, &person); err != nil {
		return auth.DirectoryAccount{}, fmt.Errorf("%w: no se entiende quién es", ErrOIDCUnavailable)
	}

	email := strings.TrimSpace(person.Email)
	if email == "" {
		return auth.DirectoryAccount{}, ErrOIDCNoEmail
	}

	name := strings.TrimSpace(person.GivenName)
	if name == "" {
		name = strings.TrimSpace(person.Name)
	}
	if name == "" {
		// A realm that does not fill in the name at least leaves its username, which is better than
		// an account with no name where nobody knows who they are talking to.
		name = strings.TrimSpace(person.PreferredUser)
	}

	return auth.DirectoryAccount{
		Origin:     auth.OriginKeycloak,
		ExternalID: strings.TrimSpace(person.Sub),
		Email:      email,
		Name:       name,
		LastName:   strings.TrimSpace(person.FamilyName),
	}, nil
}

// documento requests the realm discovery document, and remembers it.
func (o *OIDC) documento() (*discovery, error) {
	o.mu.Lock()
	if o.discovery != nil {
		documento := o.discovery
		o.mu.Unlock()
		return documento, nil
	}
	o.mu.Unlock()

	base := o.cfg.Issuer
	if o.cfg.InternalIssuer != "" {
		base = o.cfg.InternalIssuer
	}
	if !config.ValidIssuerURL(o.cfg.Issuer) || !config.ValidIssuerURL(base) {
		return nil, fmt.Errorf("%w: dirección del reino inválida", ErrOIDCUnavailable)
	}
	address := strings.TrimRight(base, "/") + "/.well-known/openid-configuration"

	peticion, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	peticion.Header.Set("Accept", "application/json")

	response, err := o.client.Do(peticion)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: el descubrimiento del reino contestó %d", ErrOIDCUnavailable, response.StatusCode)
	}

	var documento discovery
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&documento); err != nil {
		return nil, fmt.Errorf("%w: no se entiende el descubrimiento del reino", ErrOIDCUnavailable)
	}

	if documento.Issuer != o.cfg.Issuer {
		return nil, fmt.Errorf("%w: el emisor anunciado no coincide", ErrOIDCUnavailable)
	}
	for _, endpoint := range []string{documento.AuthorizationEndpoint, documento.TokenEndpoint, documento.UserInfoEndpoint} {
		if !o.endpointOfRealm(endpoint) {
			return nil, fmt.Errorf("%w: endpoint fuera del reino", ErrOIDCUnavailable)
		}
	}
	o.mu.Lock()
	o.discovery = &documento
	o.mu.Unlock()

	return &documento, nil
}

// claveDeError extracts the key from the error Keycloak returns when it does not accept the exchange,
// for the log. **The code and the token are never logged**, only the key and the short description.
func keyOfError(data []byte) string {
	var failure struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.Unmarshal(data, &failure); err != nil || failure.Error == "" {
		return "sin detalle"
	}
	if failure.Description == "" {
		return failure.Error
	}

	return failure.Error + ": " + failure.Description
}

// endpointDelReino compares origin and path boundaries; it does not accept similar prefixes.
func (o *OIDC) endpointOfRealm(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Fragment != "" || u.RawPath != "" {
		return false
	}
	base, err := url.Parse(o.cfg.Issuer)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host {
		return false
	}
	prefix := strings.TrimRight(base.Path, "/")
	if u.Path != prefix && !strings.HasPrefix(u.Path, prefix+"/") {
		return false
	}
	return config.ValidIssuerURL(u.Scheme + "://" + u.Host + u.Path)
}

// interno is only used after validating the document. It keeps the endpoint path and query.
func (o *OIDC) internal(endpoint string) string {
	if o.cfg.InternalIssuer == "" {
		return endpoint
	}
	public, _ := url.Parse(o.cfg.Issuer)
	target, _ := url.Parse(o.cfg.InternalIssuer)
	u, _ := url.Parse(endpoint)
	target.Path = strings.TrimRight(target.Path, "/") + strings.TrimPrefix(u.Path, strings.TrimRight(public.Path, "/"))
	target.RawQuery = u.RawQuery
	return target.String()
}

// KeycloakUser is the part of the Admin API user representation that the help desk needs.
type KeycloakUser struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Enabled   bool   `json:"enabled"`
}

// FindUser looks up an email through the Keycloak Admin API. The confidential client must have a
// service account allowed to view users.
func (o *OIDC) FindUser(email string) (auth.DirectoryAccount, bool, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return auth.DirectoryAccount{}, false, ErrOIDCUserNotFound
	}
	if !o.cfg.Configured() {
		return auth.DirectoryAccount{}, false, ErrOIDCNotConfigured
	}
	documento, err := o.documento()
	if err != nil {
		return auth.DirectoryAccount{}, false, err
	}
	token, err := o.adminToken(documento.TokenEndpoint)
	if err != nil {
		return auth.DirectoryAccount{}, false, err
	}
	admin, err := o.adminUsersURL(url.Values{"email": {email}, "exact": {"true"}})
	if err != nil {
		return auth.DirectoryAccount{}, false, err
	}
	peticion, err := http.NewRequest(http.MethodGet, admin, nil)
	if err != nil {
		return auth.DirectoryAccount{}, false, ErrOIDCUnavailable
	}
	peticion.Header.Set("Authorization", "Bearer "+token)
	peticion.Header.Set("Accept", "application/json")
	response, err := o.client.Do(peticion)
	if err != nil {
		return auth.DirectoryAccount{}, false, ErrOIDCUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return auth.DirectoryAccount{}, false, ErrOIDCUnavailable
	}
	var users []KeycloakUser
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&users); err != nil {
		return auth.DirectoryAccount{}, false, ErrOIDCUnavailable
	}
	for _, user := range users {
		if strings.EqualFold(user.Email, email) {
			active := user.Enabled
			return auth.DirectoryAccount{Origin: auth.OriginKeycloak, ExternalID: user.ID,
				Username: user.Username, Email: user.Email, Name: user.FirstName,
				LastName: user.LastName, Active: &active}, active, nil
		}
	}
	return auth.DirectoryAccount{}, false, ErrOIDCUserNotFound
}

// adminToken obtains a service-account token for the Admin API.
func (o *OIDC) adminToken(endpoint string) (string, error) {
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {o.cfg.ClientID},
		"client_secret": {o.cfg.ClientSecret},
	}
	peticion, err := http.NewRequest(http.MethodPost, o.internal(endpoint), strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrOIDCUnavailable
	}
	peticion.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := o.client.Do(peticion)
	if err != nil {
		return "", ErrOIDCUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", ErrOIDCUnavailable
	}
	var answer struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&answer); err != nil || answer.AccessToken == "" {
		return "", ErrOIDCUnavailable
	}
	return answer.AccessToken, nil
}

// SearchUsers searches the realm through the Admin API. It only reads users.
func (o *OIDC) SearchUsers(query string, limit int) ([]auth.DirectoryAccount, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []auth.DirectoryAccount{}, nil
	}
	if !o.cfg.Configured() {
		return nil, ErrOIDCNotConfigured
	}
	if limit < 1 || limit > 50 {
		limit = 10
	}
	documento, err := o.documento()
	if err != nil {
		return nil, err
	}
	token, err := o.adminToken(documento.TokenEndpoint)
	if err != nil {
		return nil, err
	}
	admin, err := o.adminUsersURL(url.Values{
		"search": {query},
		"max":    {strconv.Itoa(limit)},
	})
	if err != nil {
		return nil, err
	}
	peticion, err := http.NewRequest(http.MethodGet, admin, nil)
	if err != nil {
		return nil, ErrOIDCUnavailable
	}
	peticion.Header.Set("Authorization", "Bearer "+token)
	peticion.Header.Set("Accept", "application/json")
	response, err := o.client.Do(peticion)
	if err != nil {
		return nil, ErrOIDCUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, ErrOIDCUnavailable
	}
	var users []KeycloakUser
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&users); err != nil {
		return nil, ErrOIDCUnavailable
	}
	people := make([]auth.DirectoryAccount, 0, len(users))
	for i := range users {
		user := users[i]
		active := user.Enabled
		people = append(people, auth.DirectoryAccount{
			Origin: auth.OriginKeycloak, ExternalID: user.ID, Username: user.Username,
			Email: user.Email, Name: user.FirstName, LastName: user.LastName, Active: &active,
		})
	}
	return people, nil
}

// adminUsersURL converts the realm issuer into the Admin API users endpoint.
func (o *OIDC) adminUsersURL(query url.Values) (string, error) {
	base := o.cfg.InternalIssuer
	if base == "" {
		base = o.cfg.Issuer
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" || !strings.Contains(u.Path, "/realms/") {
		return "", ErrOIDCUnavailable
	}
	u.Path = strings.Replace(u.Path, "/realms/", "/admin/realms/", 1)
	u.Path = strings.TrimRight(u.Path, "/") + "/users"
	u.RawQuery = query.Encode()
	return u.String(), nil
}
