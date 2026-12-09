package services

import (
	"errors"
	"strconv"
	"strings"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/users/repositories"
	"catalina-support/backend/shared/auth"
)

// EnsureRequester returns the requester account and says whether it has just been created.
//
// The ticket creation uses it when Support or Development writes the email of a person who does
// not yet have an account. The origin is explicit: local creates the account and sends the
// invitation; AD and Keycloak only create it after checking that the external account exists and is
// active. An empty origin uses the installation's current access method. The rules are in
// docs/modules/users.md, section 18.
func (s *Service) EnsureRequester(email, name, lastName, origin string, actor auth.Identity) (auth.Account, bool, error) {
	origin = strings.TrimSpace(origin)
	if origin != "" && !auth.OriginIsValid(origin) {
		return auth.Account{}, false, ErrOriginUnknown
	}
	email = strings.TrimSpace(email)
	if !EmailIsValid(email) {
		return auth.Account{}, false, auth.ErrRequesterEmailInvalid
	}

	account, err := s.ByEmail(email)
	if err == nil {
		if !account.IsActive {
			return auth.Account{}, false, auth.ErrRequesterInactive
		}

		return account, false, nil
	}
	if !errors.Is(err, auth.ErrAccountNotFound) {
		return auth.Account{}, false, err
	}

	if origin == "" {
		if s.access == nil {
			return auth.Account{}, false, auth.ErrRequesterDirectoryDown
		}
		access, err := s.access.Access()
		if err != nil {
			return auth.Account{}, false, err
		}
		origin = access.Method
	}

	switch origin {
	case auth.OriginLocal:
		return s.createRequesterWithoutAccess(email, name, lastName)
	case auth.OriginKeycloak:
		return s.createRequesterFromKeycloak(email)
	case auth.OriginAD:
		return s.createRequesterFromDirectory(email, actor)
	default:
		return auth.Account{}, false, ErrOriginUnknown
	}
}

// createRequesterWithoutAccess creates the local account that identifies the requester and sends the
// invitation link, so the person is notified and can set a password.
func (s *Service) createRequesterWithoutAccess(email, name, lastName string) (auth.Account, bool, error) {
	name = strings.TrimSpace(name)
	lastName = strings.TrimSpace(lastName)
	if name == "" || lastName == "" {
		return auth.Account{}, false, auth.ErrRequesterNameRequired
	}

	nueva := &repositories.User{
		Name:     name,
		LastName: lastName,
		Email:    email,
		Role:     auth.RoleUser,
		Origin:   auth.OriginLocal,
		IsActive: true,
	}

	if err := s.repo.Create(nueva); err != nil {
		// If another request won the race, the account already exists and the ticket can use it.
		if existing, searchErr := s.ByEmail(email); searchErr == nil {
			if !existing.IsActive {
				return auth.Account{}, false, auth.ErrRequesterInactive
			}

			return existing, false, nil
		}

		return auth.Account{}, false, err
	}

	logs.LogSuccess("cuenta de solicitante creada desde el alta de un ticket: la #" + strconv.FormatInt(nueva.ID, 10))

	// The person must receive an account-created notification. A local account gets the
	// set-password link, which is also the way to enter the help desk; a failure does not undo the
	// account or the ticket.
	account := nueva.Account()
	if s.links != nil {
		if err := s.links.Invite(account, nil); err != nil {
			logs.LogWarning("no se pudo enviar la invitación al solicitante: " + err.Error())
		}
	} else if s.welcome != nil {
		s.welcome.Welcome(account)
	}

	return account, true, nil
}

// createRequesterFromKeycloak verifies that the person exists and is enabled in Keycloak, then creates
// the local account linked to that external identity. It never creates a Keycloak user.
func (s *Service) createRequesterFromKeycloak(email string) (auth.Account, bool, error) {
	if s.keycloak == nil {
		return auth.Account{}, false, auth.ErrRequesterKeycloakDown
	}
	data, active, err := s.keycloak.FindKeycloakUser(email)
	if err != nil {
		if errors.Is(err, auth.ErrRequesterNotInKeycloak) {
			return auth.Account{}, false, auth.ErrRequesterNotInKeycloak
		}
		return auth.Account{}, false, auth.ErrRequesterKeycloakDown
	}
	if !active {
		return auth.Account{}, false, auth.ErrRequesterInactive
	}
	account, err := s.UpsertFromDirectory(data)
	if err != nil {
		return auth.Account{}, false, err
	}
	return account, true, nil
}

// createRequesterFromDirectory looks up the person by email and creates or links them with the
// directory data. If they are not there, the ticket is not opened.
func (s *Service) createRequesterFromDirectory(email string, actor auth.Identity) (auth.Account, bool, error) {
	buscador, ok := s.directory.(DirectorySearch)
	if !ok || !buscador.DirectoryEnabled() {
		return auth.Account{}, false, auth.ErrRequesterDirectoryDown
	}

	people, err := buscador.SearchDirectory(email, true, 20)
	if err != nil {
		return auth.Account{}, false, auth.ErrRequesterDirectoryDown
	}

	for i := range people {
		if strings.EqualFold(people[i].Email, email) || strings.EqualFold(people[i].Username, email) {
			account, err := s.CreateFromDirectory(people[i].Username, auth.RoleUser, false, false, actor)
			if err != nil {
				if errors.Is(err, ErrDirectoryUnavailable) {
					return auth.Account{}, false, auth.ErrRequesterDirectoryDown
				}
				if errors.Is(err, ErrDirectoryNotFound) {
					return auth.Account{}, false, auth.ErrRequesterNotInDirectory
				}

				return auth.Account{}, false, err
			}

			return account, true, nil
		}
	}

	return auth.Account{}, false, auth.ErrRequesterNotInDirectory
}
