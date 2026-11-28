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
// The ticket creation uses it when Support writes the email of a person who does not yet have an
// account. The local account is born **without a password and without an invitation email**: it
// identifies and notifies, but it does not grant access. With AD it is created or linked from the
// directory; with Keycloak it cannot be searched and it is rejected. The rules are in
// docs/modules/users.md, section 18.
func (s *Service) EnsureRequester(email, name, lastName string, actor auth.Identity) (auth.Account, bool, error) {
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

	if s.access == nil {
		return auth.Account{}, false, auth.ErrRequesterDirectoryDown
	}
	access, err := s.access.Access()
	if err != nil {
		return auth.Account{}, false, err
	}

	switch access.Method {
	case auth.OriginLocal:
		return s.createLocalRequester(email, name, lastName)
	case auth.OriginAD:
		return s.createRequesterFromDirectory(email, actor)
	case auth.OriginKeycloak:
		return auth.Account{}, false, auth.ErrRequesterAccountExists
	default:
		return auth.Account{}, false, ErrOriginUnknown
	}
}

// createLocalRequester creates the minimum account that identifies the requester. It sends no email
// and sets no password: it does not give access to the platform.
func (s *Service) createLocalRequester(email, name, lastName string) (auth.Account, bool, error) {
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

	return nueva.Account(), true, nil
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
