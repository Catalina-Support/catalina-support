package services

import (
	"errors"
	"strconv"
	"strings"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/users/repositories"
	"catalina-support/backend/shared/auth"
)

// The keys of the actions added to the module (docs/modules/users.md, section 9).
var (
	ErrSelfDeactivation = errors.New("users.selfDeactivation")
	ErrOriginInUse      = errors.New("users.origin.inUse")
	// ErrStateHasItsOwnAction: the state is not changed by the general `PATCH`.
	//
	// The document says so with its reason (docs/modules/users.md, section 4): deactivating has its
	// own route "so that nobody can be deactivated by accident while editing their name". That
	// intention is honored here, instead of leaving the field loose.
	ErrStateHasItsOwnAction = errors.New("users.stateHasItsOwnAction")
)

// The notices that accompany an action that is indeed done, but is worth knowing. They are not errors:
// the action is carried out.
const (
	// AvisoDirectorioVuelve: a directory account is not deprived of access from here; if it is still
	// active there, it will sign in again on its own (docs/modules/users.md, section 7).
	NoticeDirectorioVuelve = "users.directoryMayReturn"
)

// Filters of the account list.
type Filters struct {
	Role     string
	Origin   string
	IsActive *bool
	Query    string
}

// Page is a page of accounts, with what the screen needs to render pagination.
type Page struct {
	Accounts []auth.Account
	Total    int64
	Page     int
	PerPage  int
}

// UpsertFromDirectory creates, links or updates the account of someone who has signed in through the
// directory (docs/modules/auth.md, section 5.4).
//
// The four situations, in this order:
//
//  1. **There already is an account from that directory**: it is looked up by its external identifier,
//     which is what rules when someone changes email in the company. Name, last names and email are
//     updated.
//  2. **There is an account with that email**: it is **linked** to the directory. Its local password
//     stops working —the database does not allow a password on a directory account— and from then on
//     the directory rules. The role is not touched: the person is the same, and what changes is where
//     their password comes from.
//  3. **There is no account**: it is created with the `user` role, which is the automatic creation on
//     first sign-in.
//  4. **It was deactivated and the directory has it active**: it is reactivated. The coexistence rule
//     says so: if it is active there, it signs in again on its own (rule 6).
func (s *Service) UpsertFromDirectory(data auth.DirectoryAccount) (auth.Account, error) {
	email := strings.TrimSpace(data.Email)
	externo := strings.TrimSpace(data.ExternalID)

	if !EmailIsValid(email) {
		return auth.Account{}, ErrEmailInvalid
	}
	if !auth.OriginIsValid(data.Origin) || data.Origin == auth.OriginLocal {
		return auth.Account{}, ErrOriginUnknown
	}

	// 1. By the directory identifier.
	if externo != "" {
		user, err := s.repo.FindByExternalID(data.Origin, externo)
		if err == nil {
			return s.updateFromTheDirectorio(user, data)
		}
		if !errors.Is(err, repositories.ErrUserNotFound) {
			return auth.Account{}, err
		}
	}

	// 2. By email.
	user, err := s.repo.FindByEmail(email)
	if err == nil {
		return s.updateFromTheDirectorio(user, data)
	}
	if !errors.Is(err, repositories.ErrUserNotFound) {
		return auth.Account{}, err
	}

	// 3. There is none: it is created, with the installation language.
	id := externo
	name := strings.TrimSpace(data.Name)
	last_names := strings.TrimSpace(data.LastName)

	nueva := &repositories.User{
		Name:     name,
		LastName: last_names,
		Email:    email,
		Role:     auth.RoleUser,
		Origin:   data.Origin,
		IsActive: true,
	}
	if id != "" {
		nueva.ExternalID = &id
	}

	if err := s.repo.Create(nueva); err != nil {
		return auth.Account{}, err
	}

	logs.LogSuccess("cuenta creada al entrar por el directorio: la #" + strconv.FormatInt(nueva.ID, 10))

	return nueva.Account(), nil
}

// It leaves the account with what the directory says.
func (s *Service) updateFromTheDirectorio(user repositories.User, data auth.DirectoryAccount) (auth.Account, error) {
	email := strings.TrimSpace(data.Email)

	// If the new email already belongs to another account, it cannot continue: the database does not
	// allow two accounts with the same email, and choosing one would be deciding for its owner. It is
	// said, and it stays in the log.
	if !strings.EqualFold(email, user.Email) {
		repetido, err := s.repo.EmailExists(email, user.ID)
		if err != nil {
			return auth.Account{}, err
		}
		if repetido {
			logs.LogWarning("el directorio trae un correo que ya es de otra cuenta: la #" + strconv.FormatInt(user.ID, 10) + " no se puede actualizar con él")
			return auth.Account{}, ErrEmailDuplicated
		}
	}

	externo := strings.TrimSpace(data.ExternalID)
	name := strings.TrimSpace(data.Name)
	last_names := strings.TrimSpace(data.LastName)

	cambios := map[string]any{
		"origin":    data.Origin,
		"is_active": true,
	}
	if name != "" {
		cambios["name"] = name
	}
	if last_names != "" {
		cambios["last_name"] = last_names
	}
	if email != "" {
		cambios["email"] = email
	}
	if externo != "" {
		cambios["external_id"] = externo
	}
	if user.Origin == auth.OriginLocal {
		// When linking, the local password stops working: it is the coexistence rule, and the
		// database requires that a directory account has no password of its own.
		cambios["password_hash"] = nil
	}

	if err := s.repo.UpdateFields(user.ID, cambios); err != nil {
		return auth.Account{}, err
	}

	updated, err := s.ByID(user.ID)
	if err != nil {
		return auth.Account{}, err
	}

	return updated, nil
}

// List returns the list of accounts, with its filters and its pagination.
//
// Support and Administrator see the list: Support needs it to find whoever reports, and that is why
// **it does not carry anyone's profile** beyond what the list itself shows
// (docs/modules/users.md, section 4).
// SearchRequesters finds people for the operational requester picker.
//
// Local searches the database. AD and Keycloak only read the external source and never create or
// modify anything there; the caller receives candidates and the ticket creation validates them again.
func (s *Service) SearchRequesters(query, origin string, limit int) ([]auth.RequesterCandidate, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []auth.RequesterCandidate{}, nil
	}
	if limit < 1 || limit > 20 {
		limit = 10
	}
	switch origin {
	case auth.OriginLocal:
		active := true
		users, err := s.repo.List(repositories.Filters{Query: query, IsActive: &active}, 1, limit)
		if err != nil {
			return nil, err
		}
		people := make([]auth.RequesterCandidate, 0, len(users))
		for i := range users {
			account := users[i].Account()
			people = append(people, auth.RequesterCandidate{
				Email: account.Email, Name: account.Name, LastName: account.LastName,
				Origin: account.Origin,
			})
		}
		return people, nil
	case auth.OriginAD:
		finder, ok := s.directory.(DirectorySearch)
		if !ok || !finder.DirectoryEnabled() {
			return nil, auth.ErrRequesterDirectoryDown
		}
		people, err := finder.SearchDirectory(query, true, limit)
		if err != nil {
			return nil, auth.ErrRequesterDirectoryDown
		}
		return candidatesOfDirectory(people), nil
	case auth.OriginKeycloak:
		if s.keycloak == nil {
			return nil, auth.ErrRequesterKeycloakDown
		}
		people, err := s.keycloak.SearchKeycloakUsers(query, limit)
		if err != nil {
			return nil, auth.ErrRequesterKeycloakDown
		}
		return candidatesOfDirectory(people), nil
	default:
		return nil, ErrOriginUnknown
	}
}

func candidatesOfDirectory(people []auth.DirectoryAccount) []auth.RequesterCandidate {
	candidates := make([]auth.RequesterCandidate, 0, len(people))
	for i := range people {
		person := people[i]
		if person.Active != nil && !*person.Active {
			continue
		}
		candidates = append(candidates, auth.RequesterCandidate{
			Email: person.Email, Name: person.Name, LastName: person.LastName,
			Origin: person.Origin, Username: person.Username,
		})
	}
	return candidates
}

func (s *Service) List(filters Filters, page, byPage int) (Page, error) {
	if page < 1 {
		page = 1
	}
	// A cap: without it, a request with `perPage=100000` takes the whole table.
	if byPage < 1 || byPage > 100 {
		byPage = 25
	}

	// A filter with a value that does not exist is not an error: it returns the empty list, which is
	// what whoever has just typed a search wrong expects.
	ofRepositorio := repositories.Filters{
		Role:     strings.TrimSpace(filters.Role),
		Origin:   strings.TrimSpace(filters.Origin),
		IsActive: filters.IsActive,
		Query:    strings.TrimSpace(filters.Query),
	}

	total, err := s.repo.Count(ofRepositorio)
	if err != nil {
		return Page{}, err
	}

	users, err := s.repo.List(ofRepositorio, page, byPage)
	if err != nil {
		return Page{}, err
	}

	accounts := make([]auth.Account, 0, len(users))
	for _, user := range users {
		accounts = append(accounts, user.Account())
	}

	return Page{Accounts: accounts, Total: total, Page: page, PerPage: byPage}, nil
}

// PatchInput is what can be changed in an account.
//
// The fields are pointers because "do not touch it" has to be distinguished from "leave it empty": a
// `PATCH` that does not send the role is not saying the account should be left without a role.
type PatchInput struct {
	Name     *string
	LastName *string
	Email    *string
	Role     *string
	IsAdmin  *bool
	IsActive *bool
}

// Patch changes an account, with the rules of who can do what.
//
// **Support only changes the name and last names**: the email, the role and the state are someone
// else's decisions (docs/modules/users.md, section 4). It is a rule that depends on the data —which
// fields arrive— and that is why it is checked here and not in the route.
func (s *Service) Patch(id int64, input PatchInput, actor auth.Identity) (auth.Account, error) {
	return s.patch(id, input, actor, false)
}

// patch is the change of an account, with `propio` true when it is the requester's own.
//
// The difference matters: **Support's limit is for editing others**. Support only changes another
// person's name and last names, but in their own profile they change what anyone does: their name,
// their last names and their language. Applying that limit to their own profile would prevent them
// from changing their language.
func (s *Service) patch(id int64, input PatchInput, actor auth.Identity, propio bool) (auth.Account, error) {
	isAdministrator := actor.IsAdministrator()

	if !propio && !isAdministrator {
		// Support editing another person: only the name and last names.
		if input.Email != nil || input.Role != nil || input.IsAdmin != nil || input.IsActive != nil {
			return auth.Account{}, ErrRoleNotAllowed
		}
	}

	// The state is not changed here, and it is rejected **before reading anything**: deactivating has
	// its own action, which is the one that prevents deactivating oneself.
	if input.IsActive != nil {
		return auth.Account{}, ErrStateHasItsOwnAction
	}

	current, err := s.ByID(id)
	if err != nil {
		return auth.Account{}, err
	}

	cambios := map[string]any{}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return auth.Account{}, ErrNameRequired
		}
		cambios["name"] = name
	}

	if input.LastName != nil {
		last_names := strings.TrimSpace(*input.LastName)
		if last_names == "" {
			return auth.Account{}, ErrNameRequired
		}
		cambios["last_name"] = last_names
	}

	if input.Email != nil {
		email := strings.TrimSpace(*input.Email)
		if !EmailIsValid(email) {
			return auth.Account{}, ErrEmailInvalid
		}

		repetido, err := s.repo.EmailExists(email, id)
		if err != nil {
			return auth.Account{}, err
		}
		if repetido {
			return auth.Account{}, ErrEmailDuplicated
		}

		cambios["email"] = email
	}

	if input.Role != nil {
		role := strings.TrimSpace(*input.Role)
		if !auth.RoleIsValid(role) || !CanAssignRole(actor, role) {
			return auth.Account{}, ErrRoleNotAllowed
		}
		cambios["role"] = role
	}

	if input.IsAdmin != nil {
		if !isAdministrator || (!actor.Factory && actor.ID == id) {
			return auth.Account{}, ErrRoleNotAllowed
		}
		role := current.Role
		if input.Role != nil {
			role = strings.TrimSpace(*input.Role)
		}
		if *input.IsAdmin && role != auth.RoleSupport && role != auth.RoleDevelopment {
			return auth.Account{}, ErrRoleNotAllowed
		}
		cambios["is_admin"] = *input.IsAdmin
	}

	if len(cambios) == 0 {
		return current, nil
	}

	var writeErr error
	if input.IsAdmin != nil && *input.IsAdmin != current.IsAdmin {
		action := "revoked"
		if *input.IsAdmin {
			action = "granted"
		}
		var actorID *int64
		if !actor.Factory {
			value := actor.ID
			actorID = &value
		}
		writeErr = s.repo.UpdateFieldsWithAdminEvent(id, cambios, actorID, actor.FullName(), action)
	} else {
		writeErr = s.repo.UpdateFields(id, cambios)
	}
	if writeErr != nil {
		return auth.Account{}, translateUser(writeErr)
	}

	return s.ByID(id)
}

// PatchOwn changes one's own profile: name, last names and language, and nothing else.
func (s *Service) PatchOwn(input PatchInput, actor auth.Identity) (auth.Account, error) {
	if input.Role != nil || input.IsAdmin != nil || input.Email != nil {
		// The email and the role are someone else's decisions (section 8).
		return auth.Account{}, ErrRoleNotAllowed
	}

	if input.IsActive != nil {
		// And the state is changed with its own action, never by editing the account.
		return auth.Account{}, ErrStateHasItsOwnAction
	}

	if actor.Factory {
		// The factory account is not in the accounts table: there is no row to change. Its name and
		// its password live in the installation settings.
		return auth.Account{}, auth.ErrAccountNotFound
	}

	return s.patch(actor.ID, input, actor, true)
}

// Deactivate deactivates an account.
//
// Deactivating deletes nothing: the account stops being able to sign in and the tickets it has keep
// telling their story with its name (docs/modules/users.md, section 7).
func (s *Service) Deactivate(id int64, actor auth.Identity) (auth.Account, []string, error) {
	if !actor.Factory && actor.ID == id {
		// Deactivating oneself is being out instantly, and whoever does it cannot come back: someone
		// else has to reactivate them.
		return auth.Account{}, nil, ErrSelfDeactivation
	}

	account, err := s.ByID(id)
	if err != nil {
		return auth.Account{}, nil, err
	}

	if err := s.repo.UpdateFields(id, map[string]any{"is_active": false}); err != nil {
		return auth.Account{}, nil, translateUser(err)
	}

	account.IsActive = false

	// A directory account is not deprived of access from here: a notice is given, and the interface
	// says it.
	var notices []string
	if account.IsDirectory() {
		notices = append(notices, NoticeDirectorioVuelve)
	}

	return account, notices, nil
}

// Activate reactivates an account.
func (s *Service) Activate(id int64, actor auth.Identity) (auth.Account, error) {
	account, err := s.ByID(id)
	if err != nil {
		return auth.Account{}, err
	}

	if account.IsDirectory() {
		return s.reactivarOfDirectorio(account)
	}

	if err := s.repo.UpdateFields(id, map[string]any{"is_active": true}); err != nil {
		return auth.Account{}, translateUser(err)
	}

	account.IsActive = true
	return account, nil
}

// reactivarDeDirectorio gives access back to a directory account, and **not blindly**: it checks with
// the directory first, because giving it back to someone who is no longer there would be giving back
// access they cannot use —their password is from there— (docs/modules/users.md, section 5, point 4).
//
// The two paths are not checked the same way, and it is on purpose:
//
//   - **AD**: the directory is asked whether it still knows that person, with the same search used to
//     sign in. If they do not appear, `users.directory.notFound`.
//   - **Keycloak**: it is not asked. Doing so would require a **service account with read permission
//     inside the realm**, and that is not asked of whoever administers Keycloak for a button that fixes
//     itself: that account **signs in through its path and is reactivated on sign-in** (rule 6 of the
//     coexistence rules). It is told that way, which is more useful than a "it cannot be done".
func (s *Service) reactivarOfDirectorio(account auth.Account) (auth.Account, error) {
	if account.Origin == auth.OriginKeycloak {
		return auth.Account{}, ErrDirectoryActivatesItself
	}

	if s.directory == nil {
		// An AD path without a connected directory: there is no one to ask.
		return auth.Account{}, ErrDirectoryUnavailable
	}

	itConoce, err := s.directory.Knows(account.Email)
	if err != nil {
		// The reason goes to the log —the directory being down, the service account misconfigured—
		// and the screen gets that it cannot be checked right now, which is what the requester
		// understands.
		logs.LogWarning("no se pudo comprobar con el directorio si la cuenta #" +
			strconv.FormatInt(account.ID, 10) + " sigue allí: " + err.Error())
		return auth.Account{}, ErrDirectoryUnavailable
	}
	if !itConoce {
		return auth.Account{}, ErrDirectoryNotFound
	}

	if err := s.repo.UpdateFields(account.ID, map[string]any{"is_active": true}); err != nil {
		return auth.Account{}, translateUser(err)
	}

	account.IsActive = true
	return account, nil
}

// ChangeOrigin changes the origin of an account.
//
// It is one of the dangerous actions: it is one of the two that can leave someone unable to sign in,
// and that is why it has its own route and its permission (docs/modules/users.md, section 4).
func (s *Service) ChangeOrigin(id int64, origin string, externalID string, actor auth.Identity) (auth.Account, error) {
	origin = strings.TrimSpace(origin)
	if !auth.OriginIsValid(origin) {
		return auth.Account{}, ErrOriginUnknown
	}

	account, err := s.ByID(id)
	if err != nil {
		return auth.Account{}, err
	}

	if account.Origin == origin {
		return account, nil
	}

	// The origin of an **active** directory account is not changed: the directory still rules there,
	// and it would sign in again through its path (section 5).
	if account.IsDirectory() && account.IsActive {
		return auth.Account{}, ErrOriginInUse
	}

	if origin != auth.OriginLocal {
		// Moving to `ad` or `keycloak` is not done by hand either, for the same reason as creation:
		// **the origin of a directory account is set by the directory**, when that person signs in
		// through its path (docs/modules/users.md, section 5, point 4).
		return auth.Account{}, ErrOriginByDirectory
	}

	if err := s.repo.UpdateFields(id, map[string]any{
		"origin":      origin,
		"external_id": nil,
	}); err != nil {
		return auth.Account{}, translateUser(err)
	}

	// When moving to local, the account is left without a password: the link is sent so it sets one,
	// which is the way out to avoid leaving it outside.
	account.Origin = auth.OriginLocal
	account.ExternalID = ""

	if !account.HasPassword() {
		if s.links == nil {
			return account, errors.New("no hay módulo de contraseñas conectado: no se puede mandar el enlace")
		}
		if err := s.links.Invite(account, actorID(actor)); err != nil {
			return account, err
		}
	}

	return account, nil
}

// translateUser turns the repository errors into the module ones.
func translateUser(err error) error {
	if errors.Is(err, repositories.ErrUserNotFound) {
		return auth.ErrAccountNotFound
	}
	return err
}
