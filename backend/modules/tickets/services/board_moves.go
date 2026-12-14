package services

import (
	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// MoveOption is a movement the Kanban board offers for a card. The board does not decide on its
// own which transitions exist: the tickets module returns them and the screen only paints them.
type MoveOption struct {
	State           string
	RequiresComment bool
	// Resolutions is empty when the move is not an internal resolution. When it is, it lists the
	// results that can be chosen: `work`, `returned` or both.
	Resolutions []string
	// Reopen marks the `closed -> in_progress` movement, which goes through the reopen action
	// instead of the generic state change.
	Reopen bool
}

// BoardMoves returns the movements the Kanban board may offer for this ticket and this actor.
//
// It is a view of the transitions the tickets module already enforces, not a second rule set: the
// real movement still goes through MoveWithResolution, Reopen or Assign, which validate the
// transition, the permission and the required text.
func BoardMoves(ticket Ticket, actor auth.Identity) []MoveOption {
	if !actor.IsAdministrator() && actor.Role != auth.RoleDevelopment {
		return nil
	}

	if ticket.Internal {
		return internalBoardMoves(ticket.State)
	}
	if ticket.RequestType != "development" {
		return nil
	}
	return developmentBoardMoves(ticket.State)
}

func internalBoardMoves(state string) []MoveOption {
	switch state {
	case repositories.StateNew, repositories.StateAssigned:
		return []MoveOption{
			{State: repositories.StateInProgreso},
			{
				State:           repositories.StateResolved,
				RequiresComment: true,
				Resolutions:     []string{ResolutionReturned},
			},
		}
	case repositories.StateInProgreso:
		return []MoveOption{
			{State: repositories.StateWaiting},
			{
				State:           repositories.StateResolved,
				RequiresComment: true,
				Resolutions:     []string{ResolutionTrabajo, ResolutionReturned},
			},
		}
	case repositories.StateWaiting:
		return []MoveOption{
			{State: repositories.StateInProgreso},
			{
				State:           repositories.StateResolved,
				RequiresComment: true,
				Resolutions:     []string{ResolutionTrabajo, ResolutionReturned},
			},
		}
	case repositories.StateResolved:
		return []MoveOption{{State: repositories.StateInProgreso}}
	default:
		return nil
	}
}

func developmentBoardMoves(state string) []MoveOption {
	switch state {
	case repositories.StateNew, repositories.StateAssigned:
		return []MoveOption{
			{State: repositories.StateInProgreso},
			{State: repositories.StateClosed, RequiresComment: true},
		}
	case repositories.StateInProgreso:
		return []MoveOption{
			{State: repositories.StateWaiting},
			{State: repositories.StateResolved, RequiresComment: true},
			{State: repositories.StateClosed, RequiresComment: true},
		}
	case repositories.StateWaiting:
		return []MoveOption{
			{State: repositories.StateInProgreso},
			{State: repositories.StateResolved, RequiresComment: true},
			{State: repositories.StateClosed, RequiresComment: true},
		}
	case repositories.StateResolved:
		return []MoveOption{
			{State: repositories.StateInProgreso},
			{State: repositories.StateClosed, RequiresComment: true},
		}
	case repositories.StateClosed:
		return []MoveOption{{State: repositories.StateInProgreso, Reopen: true}}
	default:
		return nil
	}
}
