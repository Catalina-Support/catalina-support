package services

import (
	"strings"
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// The four roles, which is what decides almost everything below.
var (
	support       = auth.Identity{ID: 1, Role: auth.RoleSupport}
	development   = auth.Identity{ID: 2, Role: auth.RoleDevelopment}
	user          = auth.Identity{ID: 3, Role: auth.RoleUser}
	administrator = auth.Identity{ID: 4, Role: auth.RoleAdministrator}
)

// newTicket builds a main ticket in the requested state.
func newTicket(state string, requester int64) repositories.Ticket {
	return repositories.Ticket{ID: 10, Number: "CS-2026-0001", State: state, RequesterID: requester}
}

// TestNumbering checks the ticket number: prefix, year, four digits, and no truncation.
func TestNumbering(t *testing.T) {
	cases := []struct {
		prefix string
		year   int
		seq    int
		quiere string
	}{
		{"CS", 2026, 1, "CS-2026-0001"},
		{"CS", 2026, 42, "CS-2026-0042"},
		{"ACME", 2027, 9999, "ACME-2027-9999"},
		// From 9999 on, the number **grows**: it is neither truncated nor repeated (decision 6).
		{"CS", 2026, 10000, "CS-2026-10000"},
	}

	for _, caso := range cases {
		obtenido := repositories.ComponerNumber(caso.prefix, caso.year, caso.seq)
		if obtenido != caso.quiere {
			t.Fatalf("ComponerNumero(%q, %d, %d) = %q, se esperaba %q", caso.prefix, caso.year, caso.seq, obtenido, caso.quiere)
		}
	}

	if internal := repositories.NumberOfInternal("ACME-2026-0042"); internal != "INT-ACME-2026-0042" {
		t.Fatalf("el número del interno es %q", internal)
	}
}

// canHacerlo joins the two checks that `Move` performs: that the movement exists in the table and
// that it belongs to whoever requests it. That is what the API is expected to do, so that is what is tested.
func canHacerlo(servicio *Service, who auth.Identity, ticket repositories.Ticket, internal bool, from, to string) bool {
	return transitionExists(internal, from, to) && servicio.canRelocate(who, ticket, internal, from, to)
}

// TestMainTransitions walks the table in docs/modules/tickets.md, section 3.1.
func TestMainTransitions(t *testing.T) {
	servicio := &Service{}

	cases := []struct {
		from     string
		to       string
		who      auth.Identity
		expected bool
	}{
		// Support moves the new ticket to `in progress`.
		{repositories.StateNew, repositories.StateInProgreso, support, true},
		// Nobody jumps from `new` to `resolved`: if it was resolved, someone worked on it.
		{repositories.StateNew, repositories.StateResolved, support, false},
		{repositories.StateNew, repositories.StateClosed, support, true},
		// The user closes their own ticket, but does not move it internally.
		{repositories.StateNew, repositories.StateClosed, user, true},
		{repositories.StateNew, repositories.StateInProgreso, user, false},
		{repositories.StateInProgreso, repositories.StateWaiting, support, true},
		{repositories.StateInProgreso, repositories.StateWaiting, user, false},
		// It is resolved from `on hold` without going through `in progress` (decision 8).
		{repositories.StateWaiting, repositories.StateResolved, support, true},
		{repositories.StateWaiting, repositories.StateInProgreso, support, true},
		{repositories.StateResolved, repositories.StateClosed, support, true},
		{repositories.StateResolved, repositories.StateClosed, user, true},
		// Manual return from resolved to in progress: Support only. The history keeps the first resolution.
		{repositories.StateResolved, repositories.StateInProgreso, support, true},
		{repositories.StateResolved, repositories.StateInProgreso, user, false},
		// Close without resolving, from any open state (decision 7).
		{repositories.StateInProgreso, repositories.StateClosed, support, true},
		{repositories.StateWaiting, repositories.StateClosed, support, true},
		{repositories.StateClosed, repositories.StateInProgreso, support, false},
		// Development reads the Incident main ticket and comments; it does not move it.
		{repositories.StateNew, repositories.StateInProgreso, development, false},
		{repositories.StateNew, repositories.StateClosed, development, false},
		// The Administrator operates every ticket in 1.4.
		{repositories.StateNew, repositories.StateInProgreso, administrator, true},
		{repositories.StateNew, repositories.StateClosed, administrator, true},
	}

	for _, caso := range cases {
		ticket := newTicket(caso.from, user.ID)
		obtenido := canHacerlo(servicio, caso.who, ticket, false, caso.from, caso.to)

		if obtenido != caso.expected {
			t.Fatalf("principal %s → %s con papel %s: se esperaba %v y salió %v",
				caso.from, caso.to, caso.who.Role, caso.expected, obtenido)
		}
	}
}

// TestInternalTransitions is the table in section 3.2.
func TestInternalTransitions(t *testing.T) {
	servicio := &Service{}

	cases := []struct {
		from     string
		to       string
		who      auth.Identity
		expected bool
	}{
		{repositories.StateNew, repositories.StateInProgreso, development, true},
		{repositories.StateNew, repositories.StateInProgreso, support, false},
		{repositories.StateInProgreso, repositories.StateWaiting, development, true},
		{repositories.StateInProgreso, repositories.StateWaiting, support, false},
		// Support has read-only access to the internal ticket: it only comments.
		{repositories.StateWaiting, repositories.StateInProgreso, support, false},
		{repositories.StateWaiting, repositories.StateInProgreso, development, true},
		{repositories.StateInProgreso, repositories.StateResolved, development, true},
		{repositories.StateWaiting, repositories.StateResolved, development, true},
		// Resolving the internal ticket is not Support's job: Development works the internal ticket.
		{repositories.StateInProgreso, repositories.StateResolved, support, false},
		{repositories.StateInProgreso, repositories.StateResolved, administrator, true},
		// The internal ticket is no longer closed: its last state is resolved.
		{repositories.StateResolved, repositories.StateClosed, development, false},
		{repositories.StateResolved, repositories.StateClosed, support, false},
		{repositories.StateInProgreso, repositories.StateClosed, support, false},
		// Development reopens a resolved internal ticket; the main ticket does not move.
		{repositories.StateResolved, repositories.StateInProgreso, development, true},
		{repositories.StateResolved, repositories.StateInProgreso, support, false},
		// The user does not touch an internal ticket: they do not even see it.
		{repositories.StateInProgreso, repositories.StateInProgreso, user, false},
		{repositories.StateInProgreso, repositories.StateClosed, user, false},
	}

	for _, caso := range cases {
		obtenido := canHacerlo(servicio, caso.who, repositories.Ticket{State: caso.from}, true, caso.from, caso.to)

		if obtenido != caso.expected {
			t.Fatalf("interno %s → %s con papel %s: se esperaba %v y salió %v",
				caso.from, caso.to, caso.who.Role, caso.expected, obtenido)
		}
	}
}

// TestNonexistentMovement: what is not in the table is not done, and it is not the same as a permission.
func TestNonexistentMovement(t *testing.T) {
	cases := []struct {
		internal bool
		from     string
		to       string
		exists   bool
	}{
		// They exist: they are movements in the table, even if not everyone can perform them.
		{false, repositories.StateNew, repositories.StateInProgreso, true},
		{false, repositories.StateWaiting, repositories.StateResolved, true},
		{false, repositories.StateResolved, repositories.StateClosed, true},
		{true, repositories.StateInProgreso, repositories.StateWaiting, true},
		{true, repositories.StateResolved, repositories.StateInProgreso, true},
		{true, repositories.StateNew, repositories.StateResolved, true},
		{true, repositories.StateResolved, repositories.StateClosed, false},
		// They do not exist: nobody jumps from `new` to `resolved`, nor leaves `closed` without reopening.
		{false, repositories.StateNew, repositories.StateResolved, false},
		{false, repositories.StateResolved, repositories.StateInProgreso, true},
		{false, repositories.StateClosed, repositories.StateResolved, false},
		// `escalated → in progress` is triggered by the internal ticket, not by a hand.
		{false, repositories.StateEscalated, repositories.StateInProgreso, false},
		// And `closed → in progress` is reopening, which has its own action.
		{false, repositories.StateClosed, repositories.StateInProgreso, false},
		// Reopening an internal ticket means escalating again, and it has its own action.
		{true, repositories.StateClosed, repositories.StateInProgreso, false},
		// `new → resolved` exists only for the return with result returned.
		{true, repositories.StateNew, repositories.StateResolved, true},
	}

	for _, caso := range cases {
		if obtenido := transitionExists(caso.internal, caso.from, caso.to); obtenido != caso.exists {
			t.Fatalf("transicionExiste(%v, %s → %s) = %v, se esperaba %v",
				caso.internal, caso.from, caso.to, obtenido, caso.exists)
		}
	}
}

// TestWhoSeesWhat: the user only sees their own, and **never** an internal ticket.
func TestWhoSeesWhat(t *testing.T) {
	propio := Ticket{Number: "CS-2026-0001", Requester: &auth.Account{ID: user.ID}}
	ajeno := Ticket{Number: "CS-2026-0002", Requester: &auth.Account{ID: 99}}
	internal := Ticket{Number: "INT-CS-2026-0002", Internal: true, Requester: &auth.Account{ID: user.ID}}

	if !canView(user, propio) {
		t.Fatal("un usuario tiene que ver su propio ticket")
	}
	if canView(user, ajeno) {
		t.Fatal("un usuario no puede ver el ticket de otro")
	}
	if canView(user, internal) {
		t.Fatal("un usuario no puede ver un ticket interno, ni siquiera el de su incidencia")
	}

	// Support, Development, and Administrator see everything, including internal tickets.
	for _, who := range []auth.Identity{support, development, administrator} {
		if !canView(who, propio) || !canView(who, ajeno) || !canView(who, internal) {
			t.Fatalf("el papel %s debería verlo todo", who.Role)
		}
	}
}

// TestWhoCanAssign: the matrix of decision 50, also with the cumulative Admin capability.
//
// Support assigns the Incident main; Development assigns internal Incident and Development; the
// Administrator assigns everything. The Admin capability accumulates in 1.4.
func TestWhoCanAssign(t *testing.T) {
	servicio := &Service{}

	supportWithAdmin := auth.Identity{ID: support.ID, Role: auth.RoleSupport, IsAdmin: true}
	developmentWithAdmin := auth.Identity{ID: development.ID, Role: auth.RoleDevelopment, IsAdmin: true}
	incidentMain := Ticket{RequestType: "incident"}
	incidentInternal := Ticket{RequestType: "incident", Internal: true}
	developmentMain := Ticket{RequestType: "development"}

	cases := []struct {
		name     string
		who      auth.Identity
		ticket   Ticket
		expected bool
	}{
		{"support incident main", support, incidentMain, true},
		{"development incident main", development, incidentMain, false},
		{"user incident main", user, incidentMain, false},
		{"administrator incident main", administrator, incidentMain, true},
		{"support with admin incident main", supportWithAdmin, incidentMain, true},
		{"support internal", support, incidentInternal, false},
		{"development internal", development, incidentInternal, true},
		{"user internal", user, incidentInternal, false},
		{"administrator internal", administrator, incidentInternal, true},
		{"support development", support, developmentMain, false},
		{"development development", development, developmentMain, true},
		{"administrator development", administrator, developmentMain, true},
		{"development with admin development", developmentWithAdmin, developmentMain, true},
	}

	for _, caso := range cases {
		if obtenido := servicio.canAssign(caso.who, caso.ticket); obtenido != caso.expected {
			t.Fatalf("%s: se esperaba %v y salió %v", caso.name, caso.expected, obtenido)
		}
	}
}

// TestWhoComments: Development does not write on the main ticket; Support is who relays to the user.
func TestWhoComments(t *testing.T) {
	main := Ticket{Number: "CS-2026-0001", Requester: &auth.Account{ID: user.ID}}
	ajeno := Ticket{Number: "CS-2026-0002", Requester: &auth.Account{ID: 99}}
	internal := Ticket{Number: "INT-CS-2026-0001", Internal: true}

	cases := []struct {
		who      auth.Identity
		ticket   Ticket
		expected bool
	}{
		{support, main, true},
		{development, main, true},
		{administrator, main, true},
		{user, main, true},
		{user, ajeno, false},
		{support, internal, true},
		{development, internal, true},
		{user, internal, false},
		{administrator, internal, true},
	}

	for _, caso := range cases {
		if obtenido := canComment(caso.who, caso.ticket); obtenido != caso.expected {
			t.Fatalf("comentar %s en %s: se esperaba %v y salió %v",
				caso.who.Role, caso.ticket.Number, caso.expected, obtenido)
		}
	}
}

// TestWhoEdits: the subject and description, the requester and Support; the internal ticket, nobody.
func TestWhoEdits(t *testing.T) {
	main := Ticket{Number: "CS-2026-0001", Requester: &auth.Account{ID: user.ID}}

	if !canEdit(support, main) || !canEdit(user, main) || !canEdit(administrator, main) {
		t.Fatal("el solicitante, Soporte y el Administrador tienen que poder editar el principal")
	}
	if canEdit(development, main) {
		t.Fatal("Desarrollo lee el Incidente principal, no lo edita")
	}
	if canEdit(support, Ticket{Internal: true}) || canEdit(administrator, Ticket{Internal: true}) {
		t.Fatal("el motivo del escalado no se edita")
	}
}

// TestValidStates: the internal ticket cannot be `escalated`, because the internal ticket **is** the escalation.
func TestValidStates(t *testing.T) {
	for _, state := range repositories.StatesOfMain {
		if !stateValid(state, false) {
			t.Fatalf("el principal debería admitir %q", state)
		}
	}

	if !stateValid(repositories.StateEscalated, false) {
		t.Fatal("el principal sí puede estar escalado")
	}
	if stateValid(repositories.StateEscalated, true) {
		t.Fatal("el interno no puede estar escalado")
	}
	if stateValid("cancelado", false) {
		t.Fatal("no hay estado `cancelado`: son seis y ni uno más")
	}
}

// TestAttachments: the closed list of extensions and what can be viewed inline.
func TestAttachments(t *testing.T) {
	admitidas := []string{
		"informe.pdf", "captura.PNG", "hoja.xlsx", "notas.txt", "todo.zip", "log.log",
		// **Text and code** (2026-09-26, decision 54): it is what is sent when the case is a
		// query that fails or a deployment that does not start.
		"consulta.sql", "datos.json", "config.xml", "docker-compose.yml", "nginx.conf",
		"script.sh", "tarea.py", "app.js", "Consulta.java", ".htaccess", "copia.bak",
		"paquete.tar", "paquete.gz", "paquete.7z",
	}
	for _, name := range admitidas {
		if !extensionAdmitida(name) {
			t.Fatalf("%q debería admitirse", name)
		}
	}

	// What is not in the closed list is rejected, and `html` stays out: “anything” is not admitted
	// and then checked.
	rejecteds := []string{"binario.exe", "sin-extension", "hoja.html", "pagina.htm", "app.apk"}
	for _, name := range rejecteds {
		if extensionAdmitida(name) {
			t.Fatalf("%q no debería admitirse", name)
		}
	}

	// **`svg` does not enter**: it can carry code inside and the browser executes it when opening it.
	if extensionAdmitida("dibujo.svg") {
		t.Fatal("el svg no puede admitirse como adjunto")
	}

	// **Text and code are stored with their type** —which is what the API says they are— and **are downloaded
	// like everything that is not previewed**: `octet-stream` and `attachment`, which is what prevents a
	// file from opening by itself in the browser. They are never rendered inline.
	if kind := kindOfFile("consulta.sql"); kind != "text/plain; charset=utf-8" {
		t.Fatalf("un .sql se guarda como texto plano, y salió %q", kind)
	}
	if kind, disposicion := ServirWith("consulta.sql", true); disposicion != "attachment" || kind != "application/octet-stream" {
		t.Fatalf("un .sql se descarga como los demás, y salió %q %q", kind, disposicion)
	}
	if _, disposicion := ServirWith("script.sh", true); disposicion != "attachment" {
		t.Fatal("un archivo de código se descarga: nunca se enseña en línea")
	}

	// What can be previewed is served inline; everything else, always as a download.
	if kind, disposicion := ServirWith("captura.png", true); disposicion != "inline" || kind != "image/png" {
		t.Fatalf("una imagen debería servirse en línea, y salió %q %q", kind, disposicion)
	}
	if _, disposicion := ServirWith("informe.pdf", false); disposicion != "attachment" {
		t.Fatal("lo que no se previsualiza se descarga")
	}
	if kind, disposicion := ServirWith("hoja.xlsx", true); disposicion != "attachment" || kind != "application/octet-stream" {
		t.Fatalf("una hoja de cálculo se descarga, y salió %q %q", kind, disposicion)
	}
}

// The attachments folder: **the ticket's year and number**, which is what makes the disk
// readable and understandable (docs/modules/tickets.md, section 2.3).
func TestTicketFolder(t *testing.T) {
	cases := map[string]string{
		"CS-2026-0042":     "2026/CS-2026-0042",
		"INT-CS-2026-0042": "2026/INT-CS-2026-0042",
		"ACME-2025-0007":   "2025/ACME-2025-0007",
		// A five-digit number, which is what happens from 9999 on.
		"CS-2026-10000": "2026/CS-2026-10000",
	}

	for number, expected := range cases {
		año := 2026
		if strings.HasPrefix(number, "ACME") {
			año = 2025
		}

		if obtenido := foldersOfTicket(año, number); obtenido != expected {
			t.Fatalf("la carpeta de %q debería ser %q y es %q", number, expected, obtenido)
		}
	}

	// **Nothing from outside enters a path without being cleaned**: not a slash, nor a colon, nor a
	// `..`, nor an accent. It is the same reason why the file name is generated.
	sucios := map[string]string{
		"../../etc/passwd":           "2026/etcpasswd",
		"CS-2026-0042/../../secreto": "2026/CS-2026-0042secreto",
		"CS 2026 0042":               "2026/CS20260042",
		"cs-2026-0042":               "2026/cs-2026-0042",
		"CS-2026-0042/otra":          "2026/CS-2026-0042otra",
	}
	for sucio, expected := range sucios {
		obtenido := foldersOfTicket(2026, sucio)
		if obtenido != expected {
			t.Fatalf("la carpeta de %q debería ser %q y es %q", sucio, expected, obtenido)
		}
		if strings.Contains(obtenido, "..") || strings.Count(obtenido, "/") != 1 {
			t.Fatalf("%q no puede acabar en una ruta que se salga: %q", sucio, obtenido)
		}
	}
}

// TestFilters: page from 1 and a limit, so nobody takes the whole table.
func TestFilters(t *testing.T) {
	normalizados := NormalizeFilters(repositories.Filters{Page: 0, PerPage: 0})
	if normalizados.Page != 1 || normalizados.PerPage != 25 {
		t.Fatalf("los filtros vacíos quedan en %d/%d", normalizados.Page, normalizados.PerPage)
	}

	if grande := NormalizeFilters(repositories.Filters{Page: 2, PerPage: 100000}); grande.PerPage != 25 {
		t.Fatalf("un `perPage` enorme tiene que quedar en 25, y quedó en %d", grande.PerPage)
	}

	if valid := NormalizeFilters(repositories.Filters{Page: 3, PerPage: 50}); valid.PerPage != 50 || valid.Page != 3 {
		t.Fatal("una página razonable se respeta tal cual")
	}
}

func TestPriorities(t *testing.T) {
	for input, expectedValue := range map[string]string{
		"": repositories.PriorityMedium, " LOW ": repositories.PriorityLow,
		"high": repositories.PriorityHigh, "critical": repositories.PriorityCritical,
	} {
		obtenida, err := normalizePriority(input)
		if err != nil || obtenida != expectedValue {
			t.Fatalf("normalizarPrioridad(%q) = %q, %v; se esperaba %q", input, obtenida, err, expectedValue)
		}
	}
	if _, err := normalizePriority("urgent"); err != ErrPriorityUnknown {
		t.Fatalf("una prioridad inventada debería devolver %v y devolvió %v", ErrPriorityUnknown, err)
	}

	filters := NormalizeFilters(repositories.Filters{
		Priorities: []string{"critical", "urgent", "high", "critical"}, Order: "otro",
	})
	if filters.Order != "priority" || len(filters.Priorities) != 2 || filters.Priorities[0] != "critical" || filters.Priorities[1] != "high" {
		t.Fatalf("los filtros de prioridad no se normalizaron: %+v", filters)
	}
}

// TestMyTicketsIsOnlyAssigned keeps "My tickets" as a personal work queue: the general
// "Tickets" module is the complete list, and observed tickets do not enter the personal one.
func TestMyTicketsIsOnlyAssigned(t *testing.T) {
	service := &Service{}
	mine := support.ID

	supportFilters := service.filtersForActor(repositories.Filters{Mine: &mine, Type: TypeMain}, support)
	if supportFilters.View != repositories.ViewAssigned || supportFilters.RequestType != "incident" {
		t.Fatalf("Soporte debe recibir solo asignados de Incidente: %+v", supportFilters)
	}

	developmentFilters := service.filtersForActor(repositories.Filters{Mine: &mine, Type: TypeInternal}, development)
	if developmentFilters.View != repositories.ViewAssigned || developmentFilters.RequestType != "incident" {
		t.Fatalf("Desarrollo debe recibir solo internos asignados de Incidente: %+v", developmentFilters)
	}

	userFilters := service.filtersForActor(repositories.Filters{}, user)
	if userFilters.RequesterID == nil || *userFilters.RequesterID != user.ID || userFilters.View != "" {
		t.Fatalf("El Usuario debe recibir lo creado a su nombre: %+v", userFilters)
	}
}

// TestCapabilitiesFollowTheMatrix checks the flags the frontend receives.
func TestCapabilitiesFollowTheMatrix(t *testing.T) {
	service := &Service{}
	incidentMain := Ticket{RequestType: "incident"}
	incidentInternal := Ticket{RequestType: "incident", Internal: true}
	developmentMain := Ticket{RequestType: "development"}

	cases := []struct {
		name   string
		who    auth.Identity
		ticket Ticket
		check  func(Capabilities) bool
	}{
		{"Soporte comenta el interno pero no lo asigna", support, incidentInternal,
			func(c Capabilities) bool { return c.CanComment && !c.CanAssign && !c.CanEdit }},
		{"Soporte comenta Desarrollo pero no lo edita", support, developmentMain,
			func(c Capabilities) bool { return c.CanComment && !c.CanEdit && !c.CanAssign }},
		{"Desarrollo comenta el principal pero no lo edita", development, incidentMain,
			func(c Capabilities) bool { return c.CanComment && !c.CanEdit && !c.CanAssign }},
		{"Desarrollo modifica el interno", development, incidentInternal,
			func(c Capabilities) bool { return c.CanComment && c.CanAssign && c.CanChangePriority }},
		{"Administrador puede todo", administrator, incidentMain,
			func(c Capabilities) bool { return c.CanComment && c.CanEdit && c.CanAssign && c.CanChangeState }},
	}
	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if got := service.capabilitiesOf(caso.who, caso.ticket); !caso.check(got) {
				t.Fatalf("capacidades inesperadas: %+v", got)
			}
		})
	}
}

// TestAssignedStateTransitions covers the new phase: a ticket with a responsible person can be
// started, closed or escalated according to its flow, but it has not started yet.
func TestAssignedStateTransitions(t *testing.T) {
	service := &Service{}

	mainCases := []struct {
		who      auth.Identity
		from, to string
		expected bool
	}{
		{support, repositories.StateAssigned, repositories.StateInProgreso, true},
		{development, repositories.StateAssigned, repositories.StateInProgreso, false},
		{administrator, repositories.StateAssigned, repositories.StateInProgreso, true},
		{support, repositories.StateAssigned, repositories.StateClosed, true},
		{user, repositories.StateAssigned, repositories.StateClosed, true},
		{development, repositories.StateAssigned, repositories.StateClosed, false},
	}
	for _, caso := range mainCases {
		ticket := newTicket(caso.from, user.ID)
		if got := canHacerlo(service, caso.who, ticket, false, caso.from, caso.to); got != caso.expected {
			t.Fatalf("principal %s → %s con %s: se esperaba %v y salió %v",
				caso.from, caso.to, caso.who.Role, caso.expected, got)
		}
	}

	internalCases := []struct {
		who      auth.Identity
		from, to string
		expected bool
	}{
		{development, repositories.StateAssigned, repositories.StateInProgreso, true},
		{support, repositories.StateAssigned, repositories.StateInProgreso, false},
		{administrator, repositories.StateAssigned, repositories.StateInProgreso, true},
	}
	for _, caso := range internalCases {
		if got := canHacerlo(service, caso.who, repositories.Ticket{State: caso.from}, true, caso.from, caso.to); got != caso.expected {
			t.Fatalf("interno %s → %s con %s: se esperaba %v y salió %v",
				caso.from, caso.to, caso.who.Role, caso.expected, got)
		}
	}

	if service.canRelocateInternalWithResult(development, repositories.StateAssigned, repositories.StateResolved, ResolutionTrabajo) {
		t.Fatal("un interno asignado no puede resolverse como trabajo sin empezar")
	}
	if !service.canRelocateInternalWithResult(development, repositories.StateAssigned, repositories.StateResolved, ResolutionReturned) {
		t.Fatal("un interno asignado puede devolverse sin empezar")
	}
}

func TestStateForAssignee(t *testing.T) {
	if got := stateForAssignee(nil); got != repositories.StateNew {
		t.Fatalf("sin responsable se esperaba %q y salió %q", repositories.StateNew, got)
	}
	account := &auth.Account{ID: 1}
	if got := stateForAssignee(account); got != repositories.StateAssigned {
		t.Fatalf("con responsable se esperaba %q y salió %q", repositories.StateAssigned, got)
	}
}
