package services

import (
	"errors"
	"strings"
	"testing"

	"catalina-support/backend/shared/auth"
)

// accountsStub is a fake `Accounts` for testing mentions without a database: it only answers
// what these tests ask.
type accountsStub map[int64]auth.Account

func (c accountsStub) ByID(id int64) (auth.Account, error) {
	if account, there_is := c[id]; there_is {
		return account, nil
	}

	return auth.Account{}, errors.New("no está")
}

func (c accountsStub) ByEmail(email string) (auth.Account, error) {
	for _, account := range c {
		if strings.EqualFold(account.Email, email) {
			return account, nil
		}
	}

	return auth.Account{}, errors.New("no está")
}

func (c accountsStub) ByIDs(ids []int64) (map[int64]auth.Account, error) {
	accounts := map[int64]auth.Account{}
	for _, id := range ids {
		if account, there_is := c[id]; there_is {
			accounts[id] = account
		}
	}

	return accounts, nil
}

func (c accountsStub) ActiveByRole(role string) ([]auth.Account, error) {
	var accounts []auth.Account
	for _, account := range c {
		if account.IsActive && account.Role == role {
			accounts = append(accounts, account)
		}
	}

	return accounts, nil
}

func (c accountsStub) SearchRequesters(_query, _origin string, _limit int) ([]auth.RequesterCandidate, error) {
	people := make([]auth.RequesterCandidate, 0, len(c))
	for _, account := range c {
		if account.IsActive {
			people = append(people, auth.RequesterCandidate{
				Email: account.Email, Name: account.Name, LastName: account.LastName, Origin: account.Origin,
			})
		}
	}
	return people, nil
}

func (c accountsStub) EnsureRequester(email, _name, _lastName, _origin string, _ auth.Identity) (auth.Account, bool, error) {
	account, err := c.ByEmail(email)
	if err != nil {
		return auth.Account{}, false, auth.ErrRequesterNotInDirectory
	}

	return account, false, nil
}

// TestMentionsOfBody: the identifiers of the tagged people are extracted —once each,
// even if repeated, and in the order they appear—, and a body without mentions returns nothing.
func TestMentionsOfBody(t *testing.T) {
	withoutMenciones := []string{
		``,
		`<p>Hola, mi PC no funciona</p>`,
		`<img data-adjunto="captura.png">`,
		// A `data-mencion` that is not valid is not a mention, even if the sanitizer let it through.
		`<span data-mencion="0">x</span>`,
	}
	for _, body := range withoutMenciones {
		if ids := MencionesOfBody(body); len(ids) != 0 {
			t.Fatalf("%q no tiene menciones y salieron %v", body, ids)
		}
	}

	body := `<p><span data-mencion="12">María</span> mira esto, y tú <span data-mencion="7">Juan</span> también.</p><p>Otra vez <span data-mencion="12">María</span>.</p>`

	ids := MencionesOfBody(body)
	quiere := []int64{12, 7}

	if len(ids) != len(quiere) {
		t.Fatalf("se esperaban %v y salieron %v", quiere, ids)
	}
	for i := range quiere {
		if ids[i] != quiere[i] {
			t.Fatalf("se esperaban %v y salieron %v", quiere, ids)
		}
	}
}

// TestDifference: the **new** mentions are those that were not present before in that same body, and they are
// the only ones that put someone back as an observer (docs/modules/tickets.md, decision 63).
func TestDifference(t *testing.T) {
	cases := []struct {
		nuevos    []int64
		previouss []int64
		quiere    []int64
	}{
		// A new comment: all its mentions are new.
		{[]int64{12, 7}, nil, []int64{12, 7}},
		// Editing it without touching the mention does not add it again.
		{[]int64{12}, []int64{12}, nil},
		// Removing a mention adds nothing.
		{[]int64{12}, []int64{12, 7}, nil},
		// Adding one does.
		{[]int64{12, 7}, []int64{12}, []int64{7}},
	}

	for _, caso := range cases {
		output := diferencia(caso.nuevos, caso.previouss)
		if len(output) != len(caso.quiere) {
			t.Fatalf("diferencia(%v, %v) = %v, se esperaba %v", caso.nuevos, caso.previouss, output, caso.quiere)
		}
		for i := range caso.quiere {
			if output[i] != caso.quiere[i] {
				t.Fatalf("diferencia(%v, %v) = %v, se esperaba %v", caso.nuevos, caso.previouss, output, caso.quiere)
			}
		}
	}
}

// TestValidateMentions: Support and Development tag, and only active technicians and developers;
// an invalid mention rejects the whole body with `tickets.mention.notAllowed` (decision 59).
func TestValidateMentions(t *testing.T) {
	servicio := &Service{accounts: accountsStub{
		2: {ID: 2, Role: auth.RoleDevelopment, IsActive: true},
		5: {ID: 5, Role: auth.RoleSupport, IsActive: false},
		6: {ID: 6, Role: auth.RoleUser, IsActive: true},
	}}

	cases := []struct {
		who       auth.Identity
		menciones []int64
		previouss []int64
		expected  bool
	}{
		// Support and Development tag an active colleague.
		{support, []int64{2}, nil, true},
		{development, []int64{2}, nil, true},
		// A user and the Administrator do not tag.
		{user, []int64{2}, nil, false},
		{administrator, []int64{2}, nil, false},
		// An inactive account, a user, or someone who does not exist, either.
		{support, []int64{5}, nil, false},
		{support, []int64{6}, nil, false},
		{support, []int64{99}, nil, false},
		// And a body without mentions checks nothing: a user comments as usual.
		{user, nil, nil, true},
		// **A user can keep a mention they did not add** (2026-09-27): if the text already
		// carried it, saving it is not tagging anyone. What they cannot do is introduce a new one.
		{user, []int64{2}, []int64{2}, true},
		{user, []int64{2, 7}, []int64{2}, false},
	}

	for _, caso := range cases {
		err := servicio.validateMenciones(caso.menciones, caso.previouss, caso.who)

		if caso.expected && err != nil {
			t.Fatalf("el papel %s con %v (antes %v) debería valer y salió %v", caso.who.Role, caso.menciones, caso.previouss, err)
		}
		if !caso.expected && !errors.Is(err, ErrMentionNotAllowed) {
			t.Fatalf("el papel %s con %v debería rechazarse con %v y salió %v", caso.who.Role, caso.menciones, ErrMentionNotAllowed, err)
		}
	}
}
