// Package controllers is the HTTP layer of the auth module: it reads the request, calls the service
// and responds. Permissions are set by the middleware on the route
// (docs/users-and-permissions.md, section 10).
package controllers

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/auth/dtos"
	"catalina-support/backend/modules/auth/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// KeyInternal is what is returned when the failure is ours: without detail, and with the detail in
// the log.
const KeyInternal = "error interno"

// AuthController handles the login and password endpoints.
type AuthController struct {
	service *services.Service
}

// NewAuthController builds the controller.
func NewAuthController(service *services.Service) *AuthController {
	return &AuthController{service: service}
}

// Methods says how this installation is entered.
//
// It is **public**: the login screen reads it before anyone has signed in, and it carries no data
// about anyone, only the method that is set (docs/modules/auth.md, decision 27).
func (c *AuthController) Methods(w http.ResponseWriter, r *http.Request) {
	caminos, err := c.service.Methods()
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.MethodsResponse{
		Method:   caminos.Method,
		Local:    caminos.Local,
		AD:       caminos.AD,
		Keycloak: caminos.Keycloak,
	})
}

// Login signs in with email and password.
func (c *AuthController) Login(w http.ResponseWriter, r *http.Request) {
	var input dtos.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	session, err := c.service.Login(input.Email, input.Password)
	if err != nil {
		// The attempt is logged —account, result, IP and date— and **never the password**, not even
		// the wrong one (docs/modules/auth.md, decision 14).
		logs.LogWarning("intento de entrada fallido (" + describeForLog(err) + ") desde " + ClientIP(r))
		c.fail(w, r, err)
		return
	}

	logs.LogSuccess("entrada correcta " + labelOf(session))
	httpx.WriteJSON(w, http.StatusOK, dtos.NewLoginResponse(session.Token, session.ExpiresAt, identityOf(session)))
}

// Me says who I am, which is what the frontend asks at startup to know whether its session is still
// alive and with which role.
func (c *AuthController) Me(w http.ResponseWriter, r *http.Request) {
	identity := auth.MustFromContext(r.Context())
	httpx.WriteJSON(w, http.StatusOK, dtos.MeResponse{User: dtos.NewUserResponse(identity)})
}

// Logout invalidates nothing: there is no session table. The frontend deletes its token and a trace
// is left in the log.
func (c *AuthController) Logout(w http.ResponseWriter, r *http.Request) {
	c.service.Logout(auth.MustFromContext(r.Context()))
	httpx.WriteJSON(w, http.StatusOK, dtos.Ok())
}

// Forgot asks for the recovery link. **It responds the same whether the account exists or not.**
func (c *AuthController) Forgot(w http.ResponseWriter, r *http.Request) {
	var input dtos.ForgotRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	if err := c.service.ForgotPassword(input.Email); err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.Ok())
}

// Reset sets the password with the link token, without knowing the previous one.
func (c *AuthController) Reset(w http.ResponseWriter, r *http.Request) {
	var input dtos.ResetRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	if err := c.service.ResetPassword(input.Token, input.Password, ClientIP(r)); err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.Ok())
}

// Change changes one's own password, with the current one.
func (c *AuthController) Change(w http.ResponseWriter, r *http.Request) {
	var input dtos.ChangeRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	identity := auth.MustFromContext(r.Context())
	if err := c.service.ChangePassword(identity, input.CurrentPassword, input.Password, ClientIP(r)); err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.Ok())
}

// KeycloakStart sends the browser to the Keycloak login screen.
//
// **It is a redirect and not a response with data**, on purpose: whoever signs in through Keycloak
// authenticates in Keycloak, and what is needed is for the browser to go there
// (docs/modules/auth.md, section 5.3).
func (c *AuthController) KeycloakStart(w http.ResponseWriter, r *http.Request) {
	address, err := c.service.StartKeycloak()
	if err != nil {
		// Without Keycloak configured the path does not exist, and this is only reached by typing
		// the address by hand: it says there is no path, not that something failed.
		c.fail(w, r, err)
		return
	}

	http.Redirect(w, r, address, http.StatusFound)
}

// KeycloakCallback receives the Keycloak return and leaves the person on the login screen, with their
// token or with what happened in the address fragment.
//
// **The fragment does not travel to the server**: it does not stay in the nginx logs, and the
// frontend deletes it as soon as it uses it (docs/modules/auth.md, decisions 13 and 30).
func (c *AuthController) KeycloakCallback(w http.ResponseWriter, r *http.Request) {
	parametros := r.URL.Query()

	// Keycloak reports here what happened when there is no code: someone who cancels, a
	// misconfigured client… The reason is logged —it is not anyone's data— and it continues: the
	// login screen will say that the sign-in was not completed.
	if failure := parametros.Get("error"); failure != "" {
		logs.LogWarning("Keycloak no ha devuelto código: " + failure)
	}

	http.Redirect(w, r, c.service.KeycloakCallback(parametros.Get("state"), parametros.Get("code")), http.StatusFound)
}

// fail translates the service error into the key and the code that correspond to it
// (docs/modules/auth.md, section 10).
func (c *AuthController) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, services.ErrWithoutAddressPublic):
		// **Without a public address there is no link to send** (decision 14): it is missing data
		// needed to do it, so 422 with its key.
		httpx.WriteError(w, http.StatusUnprocessableEntity, "auth.publicUrl.missing")
	case errors.Is(err, services.ErrOIDCNotConfigured):
		httpx.WriteError(w, http.StatusNotFound, "auth.oidc.notConfigured")
	case errors.Is(err, services.ErrOIDCUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "auth.oidc.unavailable")
	case errors.Is(err, services.ErrDirectoryUnavailable):
		// The directory does not respond: it is a server failure and not the writer's, and it is
		// said that way so nobody starts looking for a password they have not lost
		// (docs/modules/auth.md, section 5.2).
		httpx.WriteError(w, http.StatusServiceUnavailable, "auth.directory.unavailable")
	case errors.Is(err, services.ErrDirectoryRejected):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.directory.rejected")
	case errors.Is(err, services.ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.invalidCredentials")
	case errors.Is(err, services.ErrAccountInactive):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.accountInactive")
	case errors.Is(err, services.ErrTokenExpired):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.token.expired")
	case errors.Is(err, services.ErrTokenUsed):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.token.used")
	case errors.Is(err, services.ErrPasswordTooShort):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.password.tooShort")
	case errors.Is(err, services.ErrPasswordWrong):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.password.wrong")
	case errors.Is(err, services.ErrPasswordNotLocal):
		httpx.WriteError(w, http.StatusUnauthorized, "auth.password.notLocal")
	case errors.Is(err, services.ErrSharedAccountProtected):
		httpx.WriteError(w, http.StatusForbidden, "auth.password.sharedAccount")
	default:
		// Not a single detail from inside: to the log and 500.
		logs.LogError("error inesperado en auth: " + err.Error())
		httpx.WriteError(w, http.StatusInternalServerError, KeyInternal)
	}
}

// ClientIP is the address of the caller.
//
// Behind nginx, `RemoteAddr` is the proxy's, so the header nginx sets with the real address is used
// (docs/modules/auth.md, section 7). The first one in `X-Forwarded-For` is taken and not the last:
// it is set by the proxy in front, which is the only one trusted.
func ClientIP(r *http.Request) string {
	if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); real != "" {
		return real
	}

	if reenviada := r.Header.Get("X-Forwarded-For"); reenviada != "" {
		if first, _, there_is := strings.Cut(reenviada, ","); there_is {
			return strings.TrimSpace(first)
		}
		return strings.TrimSpace(reenviada)
	}

	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}

	return r.RemoteAddr
}

// identityOf translates the session into the identity that is shown.
func identityOf(session services.Session) auth.Identity {
	if session.Factory {
		return auth.FactoryIdentity()
	}
	return session.Account.Identity()
}

// labelOf describes the account for the log **without personal data**: neither the name nor the
// email, only the identifier.
func labelOf(session services.Session) string {
	if session.Factory {
		return "de la cuenta de fábrica"
	}
	return "de la cuenta #" + strconv.FormatInt(session.Account.ID, 10)
}

// describeForLog gives what is written in the log when a sign-in fails: the error key, and the
// detail if there is one. The password does not appear anywhere, neither the right nor the wrong one.
func describeForLog(err error) string { return err.Error() }
