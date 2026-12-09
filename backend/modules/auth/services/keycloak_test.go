package services

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// reino holds what the OIDC path needs: discovery, the exchange and reading who the person is. A real
// server is started instead of doubling the HTTP client because what has to be tested is **the
// protocol**: what is requested, with what, and what is done with what arrives.
type realm struct {
	server *httptest.Server
	// peticiones counts the times discovery has been requested: it has to be once.
	peticiones int

	// what each step answers; it is changed from each test.
	person       map[string]any
	canje        int
	withoutEmail bool
}

func newRealm(t *testing.T) *realm {
	t.Helper()

	r := &realm{
		person: map[string]any{
			"sub":                "9f1c",
			"email":              "ana.keycloak@ejemplo.com",
			"given_name":         "Ana",
			"family_name":        "Pérez",
			"preferred_username": "ana",
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		r.peticiones++
		json.NewEncoder(w).Encode(map[string]string{
			"issuer":                 r.server.URL,
			"authorization_endpoint": r.server.URL + "/auth",
			"token_endpoint":         r.server.URL + "/token",
			"userinfo_endpoint":      r.server.URL + "/userinfo",
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, peticion *http.Request) {
		_ = peticion.ParseForm()
		if r.canje != 0 {
			w.WriteHeader(r.canje)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		if peticion.Form.Get("grant_type") != "authorization_code" || peticion.Form.Get("code") == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_request"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"access_token": "el-token-de-keycloak", "token_type": "Bearer"})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, peticion *http.Request) {
		if peticion.Header.Get("Authorization") != "Bearer el-token-de-keycloak" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.withoutEmail {
			delete(r.person, "email")
		}
		json.NewEncoder(w).Encode(r.person)
	})

	r.server = httptest.NewServer(mux)
	t.Cleanup(r.server.Close)

	return r
}

// The path configured against that realm.
func (r *realm) oidc() *OIDC {
	return NewOIDC(config.OIDC{
		Issuer:       r.server.URL,
		ClientID:     "catalina-support",
		ClientSecret: "el-secreto-del-cliente",
		RedirectURI:  "https://dev.catalina-support.com/api/auth/keycloak/callback",
	})
}

// The login address carries what Keycloak needs, and the `state` goes inside.
func TestAuthURL(t *testing.T) {
	r := newRealm(t)

	address, err := r.oidc().AuthURL("el-state-firmado")
	if err != nil {
		t.Fatalf("no se pudo armar la dirección: %v", err)
	}

	partes, err := url.Parse(address)
	if err != nil {
		t.Fatalf("la dirección no se entiende: %v", err)
	}
	if partes.Path != "/auth" {
		t.Fatalf("debería ir a la pantalla de entrada del reino y va a %q", partes.Path)
	}

	parametros := partes.Query()
	expectedValues := map[string]string{
		"response_type": "code",
		"client_id":     "catalina-support",
		"redirect_uri":  "https://dev.catalina-support.com/api/auth/keycloak/callback",
		"scope":         "openid email profile",
		"state":         "el-state-firmado",
	}
	for key, expected := range expectedValues {
		if obtenido := parametros.Get(key); obtenido != expected {
			t.Fatalf("%s debería ser %q y es %q", key, expected, obtenido)
		}
	}
}

// The exchange returns the person with what the rest of the system understands: origin `keycloak` and
// the `sub` as the external identifier, which is what rules when someone changes email.
func TestExchangeReadsPerson(t *testing.T) {
	r := newRealm(t)
	oidc := r.oidc()

	person, err := oidc.Exchange("el-codigo")
	if err != nil {
		t.Fatalf("debería haber canjeado: %v", err)
	}

	if person.Origin != auth.OriginKeycloak {
		t.Fatalf("el origen debería ser `keycloak` y es %q", person.Origin)
	}
	if person.ExternalID != "9f1c" {
		t.Fatalf("el identificador externo debería ser el `sub` y es %q", person.ExternalID)
	}
	if person.Email != "ana.keycloak@ejemplo.com" || person.Name != "Ana" || person.LastName != "Pérez" {
		t.Fatalf("la persona no se leyó bien: %+v", person)
	}

	// Discovery is requested once, even if it is used three times: it is one network round trip less
	// on the sign-in path.
	if _, err := oidc.AuthURL("otro-state"); err != nil {
		t.Fatalf("no se pudo volver a armar la dirección: %v", err)
	}
	if r.peticiones != 1 {
		t.Fatalf("el descubrimiento se pidió %d veces y debería pedirse una", r.peticiones)
	}
}

// Without an email there is no account: the email is what is used to sign in and to identify tickets.
func TestExchangeWithoutEmail(t *testing.T) {
	r := newRealm(t)
	r.withoutEmail = true

	if _, err := r.oidc().Exchange("el-codigo"); !errors.Is(err, ErrOIDCNoEmail) {
		t.Fatalf("se esperaba ErrOIDCNoEmail y llegó %v", err)
	}
}

// A code that Keycloak does not accept is not a Keycloak failure: it is a return that is not valid.
func TestExchangeWithInvalidCode(t *testing.T) {
	r := newRealm(t)
	r.canje = http.StatusBadRequest

	if _, err := r.oidc().Exchange("un-codigo-caducado"); !errors.Is(err, ErrOIDCRejected) {
		t.Fatalf("se esperaba ErrOIDCRejected y llegó %v", err)
	}

	// And without a code nobody is called: it is what arrives when someone cancels in Keycloak.
	if _, err := r.oidc().Exchange("  "); !errors.Is(err, ErrOIDCRejected) {
		t.Fatalf("se esperaba ErrOIDCRejected y llegó %v", err)
	}
	if r.canje != http.StatusBadRequest {
		t.Fatal("sin código no debería haberse canjeado nada")
	}
}

// With the realm down, the failure is the server's and it is said as such: it is not that the person
// did anything wrong.
func TestExchangeWithRealmDown(t *testing.T) {
	r := newRealm(t)
	oidc := r.oidc()
	r.server.Close()

	if _, err := oidc.AuthURL("el-state"); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("se esperaba ErrOIDCUnavailable y llegó %v", err)
	}

	// And also when the realm responds but the exchange does not answer.
	r2 := newRealm(t)
	oidc2 := r2.oidc()
	if _, err := oidc2.documento(); err != nil {
		t.Fatalf("el descubrimiento debería funcionar: %v", err)
	}
	r2.server.Close()
	if _, err := oidc2.Exchange("el-codigo"); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("se esperaba ErrOIDCUnavailable y llegó %v", err)
	}
}

// keycloakDeMentira is the OIDC path as seen from the service, without network.
type keycloakOfMentira struct {
	data auth.DirectoryAccount
	err  error
	// estados are the `state` values received, to check that a new one is signed on every sign-in.
	states []string
}

func (k *keycloakOfMentira) Configured() bool { return true }

func (k *keycloakOfMentira) AuthURL(state string) (string, error) {
	k.states = append(k.states, state)

	return "https://sso.ejemplo.com/auth?state=" + url.QueryEscape(state), nil
}

func (k *keycloakOfMentira) FindUser(string) (auth.DirectoryAccount, bool, error) {
	if k.err != nil {
		return auth.DirectoryAccount{}, false, k.err
	}
	return k.data, true, nil
}

func (k *keycloakOfMentira) SearchUsers(string, int) ([]auth.DirectoryAccount, error) {
	if k.err != nil {
		return nil, k.err
	}
	return []auth.DirectoryAccount{k.data}, nil
}

func (k *keycloakOfMentira) Exchange(string) (auth.DirectoryAccount, error) {
	if k.err != nil {
		return auth.DirectoryAccount{}, k.err
	}

	return k.data, nil
}

// servicioConKeycloak builds the module with the Keycloak path connected **and the method set to it**,
// which is what "the path exists" means since the installation signs in through only one.
func servicioWithKeycloak(t *testing.T, accounts *accountsOfMentira, keycloak Keycloak) *Service {
	t.Helper()

	firmante, err := auth.NewTokenManager("un-secreto-de-prueba-largo")
	if err != nil {
		t.Fatalf("no se pudo construir el firmante: %v", err)
	}

	servicio := NewService(accounts, nil, nil, firmante, Config{
		AdminPassword: "la-de-fabrica-larga",
		PublicAppURL:  "https://dev.catalina-support.com",
		TokenSecret:   "un-secreto-de-prueba-largo",
	})
	servicio.SetAccess(accesoOfMentira{
		method:   auth.MethodKeycloak,
		keycloak: config.OIDC{Issuer: "https://sso.ejemplo.com", ClientID: "catalina-support", RedirectURI: "https://x/callback"},
	})
	servicio.SetKeycloak(keycloak)

	return servicio
}

// Signing in starts with a signed `state`, different each time, and the browser ends up in Keycloak.
func TestStartKeycloak(t *testing.T) {
	keycloak := &keycloakOfMentira{}
	servicio := servicioWithKeycloak(t, &accountsOfMentira{}, keycloak)

	for i := 0; i < 2; i++ {
		address, err := servicio.StartKeycloak()
		if err != nil {
			t.Fatalf("debería haber dirección: %v", err)
		}
		if !strings.HasPrefix(address, "https://sso.ejemplo.com/auth?state=") {
			t.Fatalf("la dirección no es la del reino: %q", address)
		}
	}

	if len(keycloak.states) != 2 || keycloak.states[0] == keycloak.states[1] {
		t.Fatalf("cada entrada debería llevar su propio state: %v", keycloak.states)
	}
	for _, state := range keycloak.states {
		if err := auth.VerifyState("un-secreto-de-prueba-largo", state, time.Now()); err != nil {
			t.Fatalf("el state debería estar firmado por nosotros: %v", err)
		}
	}
}

// Without Keycloak configured there is no address: it is an installation that does not have that path.
func TestStartKeycloakWithoutPath(t *testing.T) {
	firmante, _ := auth.NewTokenManager("un-secreto-de-prueba-largo")
	servicio := NewService(&accountsOfMentira{}, nil, nil, firmante, Config{PublicAppURL: "https://ejemplo.com"})

	if _, err := servicio.StartKeycloak(); !errors.Is(err, ErrOIDCNotConfigured) {
		t.Fatalf("se esperaba ErrOIDCNotConfigured y llegó %v", err)
	}
}

// The successful return leaves the person on the login screen **with the token in the fragment**,
// which is what the browser does not send to the server (docs/modules/auth.md, decisions 13 and 30).
func TestKeycloakCallbackLeavesSession(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{}}
	keycloak := &keycloakOfMentira{data: auth.DirectoryAccount{
		Origin: auth.OriginKeycloak, ExternalID: "9f1c",
		Email: "ana.keycloak@ejemplo.com", Name: "Ana", LastName: "Pérez",
	}}
	servicio := servicioWithKeycloak(t, accounts, keycloak)

	state, err := auth.SignState("un-secreto-de-prueba-largo", servicio.now())
	if err != nil {
		t.Fatalf("no se pudo firmar el state: %v", err)
	}

	vuelta := servicio.KeycloakCallback(state, "el-codigo")

	if !strings.HasPrefix(vuelta, "https://dev.catalina-support.com/login#token=") {
		t.Fatalf("la vuelta no lleva el token al fragmento: %q", vuelta)
	}
	token := strings.TrimPrefix(vuelta, "https://dev.catalina-support.com/login#token=")
	if _, err := servicio.session.Verify(token, servicio.now()); err != nil {
		t.Fatalf("el token de la vuelta debería valer: %v", err)
	}

	// And the account was left created with what Keycloak said.
	if len(accounts.vinculadas) != 1 || accounts.vinculadas[0].Origin != auth.OriginKeycloak {
		t.Fatalf("la cuenta no se dejó al día: %+v", accounts.vinculadas)
	}
}

// **A `state` that is not valid does not sign in**, and nothing is exchanged: it is what keeps a
// return forged by someone else from being used to sign in (docs/modules/auth.md, section 5.3).
func TestKeycloakCallbackWithInvalidState(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{}}
	keycloak := &keycloakOfMentira{}
	servicio := servicioWithKeycloak(t, accounts, keycloak)

	expired, _ := auth.SignState("un-secreto-de-prueba-largo", servicio.now().Add(-10*time.Minute))

	cases := map[string]string{
		"caducado": expired,
		"de otro":  "un.state.inventado",
		"vacío":    "",
	}
	for name, state := range cases {
		vuelta := servicio.KeycloakCallback(state, "el-codigo")
		if !strings.HasSuffix(vuelta, "#error=auth.oidc.state") {
			t.Fatalf("con el state %s se esperaba el error de state y llegó %q", name, vuelta)
		}
	}

	if len(accounts.vinculadas) != 0 {
		t.Fatalf("con un state que no vale no se puede tocar ninguna cuenta: %+v", accounts.vinculadas)
	}
}

// Each failure of the path is reported with its key, and all of them leave the person on the login
// screen: this is received by a browser, so even what goes wrong has to end up somewhere.
func TestKeycloakCallbackWithFailures(t *testing.T) {
	cases := []struct {
		name     string
		keycloak Keycloak
		key      string
	}{
		{"sin correo", &keycloakOfMentira{err: ErrOIDCNoEmail}, "auth.oidc.noEmail"},
		{"rechazado", &keycloakOfMentira{err: ErrOIDCRejected}, "auth.oidc.rejected"},
		{"caído", &keycloakOfMentira{err: ErrOIDCUnavailable}, "auth.oidc.unavailable"},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			servicio := servicioWithKeycloak(t, &accountsOfMentira{}, caso.keycloak)
			state, _ := auth.SignState("un-secreto-de-prueba-largo", servicio.now())

			if vuelta := servicio.KeycloakCallback(state, "el-codigo"); !strings.HasSuffix(vuelta, "#error="+caso.key) {
				t.Fatalf("se esperaba el error %s y llegó %q", caso.key, vuelta)
			}
		})
	}

	// And without the Keycloak method, the same path says there is no path: with the installation
	// signing in elsewhere, that return is not served.
	firmante, _ := auth.NewTokenManager("un-secreto-de-prueba-largo")
	withoutCamino := NewService(&accountsOfMentira{}, nil, nil, firmante, Config{
		PublicAppURL: "https://dev.catalina-support.com",
		TokenSecret:  "un-secreto-de-prueba-largo",
	})
	withoutCamino.SetAccess(accesoOfMentira{method: auth.MethodLocal})
	if vuelta := withoutCamino.KeycloakCallback("lo-que-sea", "el-codigo"); !strings.HasSuffix(vuelta, "#error=auth.oidc.notConfigured") {
		t.Fatalf("se esperaba el error de camino no configurado y llegó %q", vuelta)
	}

	// The same when starting the sign-in: with the local method, `start` leads nowhere.
	if _, err := withoutCamino.StartKeycloak(); !errors.Is(err, ErrOIDCNotConfigured) {
		t.Fatalf("se esperaba ErrOIDCNotConfigured y llegó %v", err)
	}
}

// What `Methods` decides: with the Keycloak method, the path exists and the screen offers its button
// **instead of the form**, not in addition to it (docs/modules/auth.md, decision 27).
func TestMethodsWithKeycloak(t *testing.T) {
	servicio := servicioWithKeycloak(t, &accountsOfMentira{}, &keycloakOfMentira{})

	caminos, err := servicio.Methods()
	if err != nil {
		t.Fatalf("no se pudieron leer los caminos: %v", err)
	}
	if caminos.Method != auth.MethodKeycloak || caminos.Local || caminos.AD || !caminos.Keycloak {
		t.Fatalf("con el método en Keycloak sólo debería estar ese camino y llegó %+v", caminos)
	}
}

// An internal address changes the connection, never the issuer the browser sees.
func TestOIDCInternalConnectionWithPublicIdentity(t *testing.T) {
	public := "http://127.0.0.1:11006/sso/realms/catalina-support"
	canjes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sso/realms/catalina-support/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]string{"issuer": public, "authorization_endpoint": public + "/auth", "token_endpoint": public + "/token", "userinfo_endpoint": public + "/userinfo"})
		case "/sso/realms/catalina-support/token":
			canjes++
			r.ParseForm()
			if r.Form.Get("client_secret") != "secreto" {
				t.Error("el canje no recibió el secreto")
			}
			json.NewEncoder(w).Encode(map[string]string{"access_token": "token"})
		case "/sso/realms/catalina-support/userinfo":
			if r.Header.Get("Authorization") != "Bearer token" {
				t.Error("UserInfo no recibió el token")
			}
			json.NewEncoder(w).Encode(map[string]string{"sub": "1", "email": "prueba@demo.com"})
		default:
			t.Errorf("ruta inesperada %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	o := NewOIDC(config.OIDC{Issuer: public, InternalIssuer: server.URL + "/sso/realms/catalina-support", ClientID: "cliente", ClientSecret: "secreto", RedirectURI: "http://127.0.0.1:11001/api/auth/keycloak/callback"})
	address, err := o.AuthURL("state")
	if err != nil || !strings.HasPrefix(address, public+"/auth?") {
		t.Fatalf("autorización pública: %s, %v", address, err)
	}
	person, err := o.Exchange("code")
	if err != nil || person.Email != "prueba@demo.com" || canjes != 1 {
		t.Fatalf("canje interno: %v, %v", person, err)
	}
}

func TestOIDCRejectsForeignIssuerAndEndpoints(t *testing.T) {
	public := "https://sso.example/realms/catalina"
	for _, caso := range []struct{ name, issuer, endpoint string }{
		{"sin emisor", "", public + "/auth"},
		{"otro emisor", "https://otro.example", public + "/auth"},
		{"otro origen", public, "https://otro.example/auth"},
		{"reino parecido", public, public + "-otro/auth"},
		{"ruta relativa", public, "/auth"},
		{"salir del reino", public, public + "/../otro/auth"},
	} {
		t.Run(caso.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]string{"issuer": caso.issuer, "authorization_endpoint": caso.endpoint, "token_endpoint": public + "/token", "userinfo_endpoint": public + "/userinfo"})
			}))
			defer s.Close()
			o := NewOIDC(config.OIDC{Issuer: public, InternalIssuer: s.URL, ClientID: "cliente", RedirectURI: "https://app.example/callback"})
			if !errors.Is(o.Probe(), ErrOIDCUnavailable) {
				t.Fatal("se aceptó un descubrimiento ajeno")
			}
		})
	}
}

func TestOIDCNoFollowsRedirectWithCredentials(t *testing.T) {
	receiveds := 0
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { receiveds++; w.WriteHeader(200) }))
	defer destination.Close()
	realm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, destination.URL, 307) }))
	defer realm.Close()
	o := NewOIDC(config.OIDC{Issuer: realm.URL})
	if _, err := o.requestToken(realm.URL, "codigo"); err == nil {
		t.Fatal("la redirección no produjo un fallo")
	}
	if receiveds != 0 {
		t.Fatal("se enviaron credenciales al destino de la redirección")
	}
}

// TestFindUserUsesTheAdminAPI: the requester creation must check the realm, not create a user there.
func TestFindUserUsesTheAdminAPI(t *testing.T) {
	var askedEmail, askedExact, authorization string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/demo/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]string{
				"issuer":                 server.URL + "/realms/demo",
				"authorization_endpoint": server.URL + "/realms/demo/auth",
				"token_endpoint":         server.URL + "/realms/demo/protocol/openid-connect/token",
				"userinfo_endpoint":      server.URL + "/realms/demo/protocol/openid-connect/userinfo",
			})
		case "/realms/demo/protocol/openid-connect/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("client_id") != "catalina" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"access_token": "admin-token"})
		case "/admin/realms/demo/users":
			askedEmail = r.URL.Query().Get("email")
			askedExact = r.URL.Query().Get("exact")
			authorization = r.Header.Get("Authorization")
			json.NewEncoder(w).Encode([]map[string]any{{
				"id": "kc-1", "username": "ana", "email": "ana@example.invalid",
				"firstName": "Ana", "lastName": "Pérez", "enabled": true,
			}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	oidc := NewOIDC(config.OIDC{
		Issuer:       server.URL + "/realms/demo",
		ClientID:     "catalina",
		ClientSecret: "secret",
		RedirectURI:  "https://dev.catalina-support.com/callback",
	})
	person, active, err := oidc.FindUser("ANA@example.invalid")
	if err != nil {
		t.Fatalf("la consulta a Keycloak falló: %v", err)
	}
	if !active || person.ExternalID != "kc-1" || person.Name != "Ana" || person.Origin != auth.OriginKeycloak {
		t.Fatalf("la persona de Keycloak no se leyó bien: %+v activa=%v", person, active)
	}
	if askedEmail != "ana@example.invalid" || askedExact != "true" || authorization != "Bearer admin-token" {
		t.Fatalf("la petición al Admin API no es la esperada: email=%q exact=%q auth=%q", askedEmail, askedExact, authorization)
	}

	people, err := oidc.SearchUsers("ana", 10)
	if err != nil || len(people) != 1 || people[0].Email != "ana@example.invalid" {
		t.Fatalf("la búsqueda de Keycloak no devolvió la persona: %v %v", people, err)
	}
}
