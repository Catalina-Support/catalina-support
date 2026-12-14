package services

import (
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func TestBoardMovesForInternalTickets(t *testing.T) {
	development := auth.Identity{Role: auth.RoleDevelopment}
	admin := auth.Identity{Role: auth.RoleAdministrator}

	cases := []struct {
		name        string
		state       string
		wantTargets []string
	}{
		{"new starts or returns", repositories.StateNew, []string{repositories.StateInProgreso, repositories.StateResolved}},
		{"assigned starts or returns", repositories.StateAssigned, []string{repositories.StateInProgreso, repositories.StateResolved}},
		{"in progress waits or resolves", repositories.StateInProgreso, []string{repositories.StateWaiting, repositories.StateResolved}},
		{"waiting resumes or resolves", repositories.StateWaiting, []string{repositories.StateInProgreso, repositories.StateResolved}},
		{"resolved resumes", repositories.StateResolved, []string{repositories.StateInProgreso}},
		{"closed is read only", repositories.StateClosed, nil},
	}

	for _, actor := range []auth.Identity{development, admin} {
		for _, test := range cases {
			t.Run(actor.Role+"/"+test.name, func(t *testing.T) {
				ticket := Ticket{Internal: true, RequestType: "incident", State: test.state}
				moves := BoardMoves(ticket, actor)
				got := make([]string, 0, len(moves))
				for _, move := range moves {
					got = append(got, move.State)
				}
				if len(got) != len(test.wantTargets) {
					t.Fatalf("targets = %v, want %v", got, test.wantTargets)
				}
				for index := range got {
					if got[index] != test.wantTargets[index] {
						t.Fatalf("targets = %v, want %v", got, test.wantTargets)
					}
				}
			})
		}
	}
}

func TestBoardMovesInternalResolutionResults(t *testing.T) {
	actor := auth.Identity{Role: auth.RoleDevelopment}

	moves := BoardMoves(Ticket{Internal: true, RequestType: "incident", State: repositories.StateNew}, actor)
	resolved := moveTo(moves, repositories.StateResolved)
	if resolved == nil || !resolved.RequiresComment {
		t.Fatalf("new -> resolved must require a comment: %+v", moves)
	}
	if len(resolved.Resolutions) != 1 || resolved.Resolutions[0] != ResolutionReturned {
		t.Fatalf("new -> resolved only accepts returned: %+v", resolved.Resolutions)
	}

	moves = BoardMoves(Ticket{Internal: true, RequestType: "incident", State: repositories.StateInProgreso}, actor)
	resolved = moveTo(moves, repositories.StateResolved)
	if resolved == nil || len(resolved.Resolutions) != 2 {
		t.Fatalf("in progress -> resolved accepts work and returned: %+v", resolved)
	}
	if resolved.Resolutions[0] != ResolutionTrabajo || resolved.Resolutions[1] != ResolutionReturned {
		t.Fatalf("unexpected resolution order: %+v", resolved.Resolutions)
	}
}

func TestBoardMovesForDevelopmentTickets(t *testing.T) {
	actor := auth.Identity{Role: auth.RoleDevelopment}

	cases := []struct {
		state       string
		wantTargets []string
	}{
		{repositories.StateNew, []string{repositories.StateInProgreso, repositories.StateClosed}},
		{repositories.StateAssigned, []string{repositories.StateInProgreso, repositories.StateClosed}},
		{repositories.StateInProgreso, []string{repositories.StateWaiting, repositories.StateResolved, repositories.StateClosed}},
		{repositories.StateWaiting, []string{repositories.StateInProgreso, repositories.StateResolved, repositories.StateClosed}},
		{repositories.StateResolved, []string{repositories.StateInProgreso, repositories.StateClosed}},
		{repositories.StateClosed, []string{repositories.StateInProgreso}},
	}

	for _, test := range cases {
		t.Run(test.state, func(t *testing.T) {
			moves := BoardMoves(Ticket{RequestType: "development", State: test.state}, actor)
			if len(moves) != len(test.wantTargets) {
				t.Fatalf("moves = %+v, want %v", moves, test.wantTargets)
			}
			for index, move := range moves {
				if move.State != test.wantTargets[index] {
					t.Fatalf("moves = %+v, want %v", moves, test.wantTargets)
				}
			}
			if test.state == repositories.StateClosed && !moves[0].Reopen {
				t.Fatalf("closed development must use the reopen action: %+v", moves[0])
			}
			if test.state == repositories.StateInProgreso && moves[1].RequiresComment != true {
				t.Fatalf("resolving a development ticket requires a comment: %+v", moves[1])
			}
		})
	}
}

func TestBoardMovesRejectOtherRolesAndIncidentMainTickets(t *testing.T) {
	if moves := BoardMoves(Ticket{Internal: true, RequestType: "incident", State: repositories.StateNew}, auth.Identity{Role: auth.RoleSupport}); moves != nil {
		t.Fatalf("Support must not receive board moves: %+v", moves)
	}
	if moves := BoardMoves(Ticket{RequestType: "incident", State: repositories.StateNew}, auth.Identity{Role: auth.RoleDevelopment}); moves != nil {
		t.Fatalf("Incident main tickets are not on the board: %+v", moves)
	}
}

func moveTo(moves []MoveOption, state string) *MoveOption {
	for index := range moves {
		if moves[index].State == state {
			return &moves[index]
		}
	}
	return nil
}
