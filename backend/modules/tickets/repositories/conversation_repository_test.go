package repositories

import (
	"testing"
)

// TestAddObserverIsIdempotent runs against the real database because what is checked is the
// `ON CONFLICT`: adding the same person twice leaves **a single row**, and the repository **says
// whether it added it** —`false` the second time—, which is what makes it possible not to repeat the history entry
// (docs/modules/tickets.md, sections 2.3.1 and 5, decision 74).
func TestAddObserverIsIdempotent(t *testing.T) {
	_, _, tx := repositorioOfTest(t)

	conversacion := NewConversationRepository(tx)
	main := primerTicket(t, tx)
	account := primerUser(t, tx)
	destination := DestinationOfMain(main)

	// It starts from a thread with no observers, to count from zero.
	if _, err := conversacion.RemoveObserver(tx, account, destination); err != nil {
		t.Fatalf("RemoveObserver falló: %v", err)
	}

	nuevo, err := conversacion.AddObserver(tx, TicketObserver{
		TicketID: destination.TicketID, AccountID: account, AddedByID: account,
	})
	if err != nil {
		t.Fatalf("AddObserver falló: %v", err)
	}
	if !nuevo {
		t.Fatal("la primera vez tenía que decir que lo añadió")
	}

	otherVez, err := conversacion.AddObserver(tx, TicketObserver{
		TicketID: destination.TicketID, AccountID: account, AddedByID: account,
	})
	if err != nil {
		t.Fatalf("repetir AddObserver no debería fallar: %v", err)
	}
	if otherVez {
		t.Fatal("la segunda vez no lo añadió y no puede decir que sí")
	}

	observers, err := conversacion.Observers(tx, destination)
	if err != nil {
		t.Fatalf("Observers falló: %v", err)
	}

	cuantos := 0
	for _, observer := range observers {
		if observer.AccountID == account {
			cuantos++
		}
	}
	if cuantos != 1 {
		t.Fatalf("se esperaba una sola fila del observador %d y hay %d", account, cuantos)
	}
}
