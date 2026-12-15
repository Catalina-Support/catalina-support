// Package services contains the rules of the mail module: which markers each email accepts,
// how they are filled without breaking the HTML, and how the message is built and sent.
package services

import "fmt"

// Marker is a piece of data that can be inserted into a template.
//
// Essential marks the ones without which the email is useless —the link, the number—: the editor
// warns about it on save, although it allows saving (docs/modules/mail.md, section 4).
type Marker struct {
	Name      string
	Essential bool
}

// ErrUnknownMarker is returned when a template uses a marker that email does not accept.
type ErrUnknownMarker struct {
	Key    string
	Marker string
}

func (e ErrUnknownMarker) Error() string {
	return fmt.Sprintf("mail.marker.unknown: %s no admite %s", e.Key, e.Marker)
}

// markersFor is the closed list of markers for each email. It is the only source: the editor
// shows it, validation uses it and filling accepts nothing that is not here.
var markersFor = map[string][]Marker{
	"ticket.created": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "requester"},
		{Name: "link", Essential: true},
	},
	"ticket.escalated": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "reason"},
		{Name: "link", Essential: true},
	},
	"ticket.waitingUser": {
		{Name: "name"},
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "link", Essential: true},
	},
	"ticket.waitingSupport": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "link", Essential: true},
	},
	"ticket.resolved": {
		{Name: "name"},
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "link", Essential: true},
	},
	"ticket.closed": {
		{Name: "name"},
		{Name: "number", Essential: true},
		{Name: "link", Essential: true},
	},
	"ticket.backToSupport": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "link", Essential: true},
	},
	// The notice that you have been mentioned: template number eleven (docs/modules/tickets.md, section 5).
	"ticket.mentioned": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "link", Essential: true},
	},
	"ticket.priorityCritical": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "requester"},
		{Name: "priority"},
		{Name: "link", Essential: true},
	},
	// Public comment notice and its private counterpart both carry the comment text.
	"ticket.commented": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "author"},
		{Name: "comment", Essential: true},
		{Name: "link", Essential: true},
	},
	"ticket.privateComment": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "author"},
		{Name: "comment", Essential: true},
		{Name: "link", Essential: true},
	},
	"ticket.slaNotice1": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "priority"},
		{Name: "remaining"},
		{Name: "link", Essential: true},
	},
	"ticket.slaNotice2": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "priority"},
		{Name: "remaining"},
		{Name: "link", Essential: true},
	},
	"ticket.slaExpired": {
		{Name: "number", Essential: true},
		{Name: "subject"},
		{Name: "priority"},
		{Name: "link", Essential: true},
	},
	"auth.invitation": {
		{Name: "name"},
		{Name: "link", Essential: true},
		{Name: "expiry"},
	},
	"auth.recovery": {
		{Name: "name"},
		{Name: "link", Essential: true},
		{Name: "expiry"},
	},
	"auth.passwordChanged": {
		{Name: "name"},
		{Name: "when"},
		{Name: "ip"},
	},
	// Template number fourteen: notifies of account creation from a ticket (docs/modules/mail.md, section 19).
	"auth.accountCreated": {
		{Name: "name"},
		{Name: "link", Essential: true},
	},
}

// Languages are the languages in which each template exists.
var Languages = []string{"es", "en"}

// Keys are the eighteen keys, in the order shown in the editor.
var Keys = []string{
	"ticket.created",
	"ticket.escalated",
	"ticket.waitingUser",
	"ticket.waitingSupport",
	"ticket.resolved",
	"ticket.closed",
	"ticket.backToSupport",
	"ticket.mentioned",
	"ticket.priorityCritical",
	"ticket.privateComment",
	"ticket.commented",
	"ticket.slaNotice1",
	"ticket.slaNotice2",
	"ticket.slaExpired",
	"auth.invitation",
	"auth.recovery",
	"auth.passwordChanged",
	"auth.accountCreated",
}

// Markers returns the markers of an email, and whether the key exists.
func Markers(key string) ([]Marker, bool) {
	list, ok := markersFor[key]
	return list, ok
}

// LanguageIsValid says whether the language is one of the two that exist.
func LanguageIsValid(language string) bool {
	for _, l := range Languages {
		if l == language {
			return true
		}
	}
	return false
}
