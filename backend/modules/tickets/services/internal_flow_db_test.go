package services

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func crearInternoDePrueba(t *testing.T, tx *gorm.DB, principalID int64, numero, estado string, creadorID int64) repositories.InternalTicket {
	t.Helper()

	var id int64
	if err := tx.Raw(`INSERT INTO internal_tickets
		(ticket_id, number, state, escalation_reason, created_by_id)
		VALUES (?, ?, ?, 'Motivo de prueba', ?) RETURNING id`,
		principalID, numero, estado, creadorID).Scan(&id).Error; err != nil {
		t.Fatalf("no se pudo crear el interno de prueba: %v", err)
	}

	var interno repositories.InternalTicket
	if err := tx.Raw(`SELECT id, ticket_id, number, state, resolved_at, closed_at, resolution_kind
		FROM internal_tickets WHERE id = ?`, id).Scan(&interno).Error; err != nil {
		t.Fatalf("no se pudo leer el interno de prueba: %v", err)
	}
	return interno
}

func estadoPrincipalDePrueba(t *testing.T, tx *gorm.DB, principalID int64) string {
	t.Helper()

	var estado string
	if err := tx.Raw(`SELECT state FROM tickets WHERE id = ?`, principalID).Scan(&estado).Error; err != nil {
		t.Fatalf("no se pudo leer el estado del principal: %v", err)
	}
	return estado
}

func estadoInternoDePrueba(t *testing.T, tx *gorm.DB, internoID int64) repositories.InternalTicket {
	t.Helper()

	var interno repositories.InternalTicket
	if err := tx.Raw(`SELECT id, state, resolved_at, closed_at, resolution_kind
		FROM internal_tickets WHERE id = ?`, internoID).Scan(&interno).Error; err != nil {
		t.Fatalf("no se pudo leer el interno: %v", err)
	}
	return interno
}

// TestCierreDelPrincipalConInternoPendiente: el cierre es compartido y no se permite mientras el
// interno no esté resuelto. Cuando se resuelve, el cierre marca closed_at sin cambiar su estado.
func TestCierreDelPrincipalConInternoPendiente(t *testing.T) {
	servicio, tx, _ := servicioDeCierre(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	soporte := crearCuentaParaComentario(t, tx, auth.RoleSoporte)
	desarrollo := crearCuentaParaComentario(t, tx, auth.RoleDesarrollo)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante, soporte.ID: soporte, desarrollo.ID: desarrollo})

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateEnProgreso, principalID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	interno := crearInternoDePrueba(t, tx, principalID, "INT-"+numero, repositories.StateEnEspera, soporte.ID)
	actor := auth.Identity{ID: soporte.ID, Role: auth.RoleSoporte}

	if _, err := servicio.Move(numero, repositories.StateCerrado, "Se cierra", actor); !errors.Is(err, ErrCierreConInternoPendiente) {
		t.Fatalf("se esperaba ErrCierreConInternoPendiente y salió %v", err)
	}
	if estado := estadoPrincipalDePrueba(t, tx, principalID); estado != repositories.StateEnProgreso {
		t.Fatalf("el principal quedó en %q tras un cierre bloqueado", estado)
	}

	if err := tx.Exec(`UPDATE internal_tickets SET state = ? WHERE id = ?`, repositories.StateResuelto, interno.ID).Error; err != nil {
		t.Fatalf("no se pudo resolver el interno: %v", err)
	}
	if _, err := servicio.Move(numero, repositories.StateCerrado, "Ya está resuelto", actor); err != nil {
		t.Fatalf("el cierre con interno resuelto falló: %v", err)
	}

	cerrado := estadoInternoDePrueba(t, tx, interno.ID)
	if cerrado.State != repositories.StateResuelto {
		t.Fatalf("el interno cambió a %q; debía seguir resuelto", cerrado.State)
	}
	if cerrado.ClosedAt == nil {
		t.Fatal("el cierre del principal no dejó closed_at en el interno")
	}
	if _, err := servicio.Move(interno.Number, repositories.StateEnProgreso, "", auth.Identity{ID: desarrollo.ID, Role: auth.RoleDesarrollo}); !errors.Is(err, ErrClosed) {
		t.Fatalf("el interno cerrado debía rechazar movimientos y salió %v", err)
	}

	// Reabrir el principal quita el cierre compartido, pero no cambia el estado del interno.
	if _, err := servicio.Reopen(numero, actor); err != nil {
		t.Fatalf("reabrir el principal falló: %v", err)
	}
	reabierto := estadoInternoDePrueba(t, tx, interno.ID)
	if reabierto.ClosedAt != nil || reabierto.State != repositories.StateResuelto {
		t.Fatalf("el interno tras reabrir el principal quedó %+v", reabierto)
	}
}

// TestResolverPrincipalResuelveInternoYNoLoReabre: resolver el principal resuelve el interno, y los
// movimientos posteriores del interno no devuelven el principal a en progreso.
func TestResolverPrincipalResuelveInternoYNoLoReabre(t *testing.T) {
	servicio, tx, _ := servicioDeCierre(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	soporte := crearCuentaParaComentario(t, tx, auth.RoleSoporte)
	desarrollo := crearCuentaParaComentario(t, tx, auth.RoleDesarrollo)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante, soporte.ID: soporte, desarrollo.ID: desarrollo})

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateEnProgreso, principalID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	interno := crearInternoDePrueba(t, tx, principalID, "INT-"+numero, repositories.StateEnEspera, soporte.ID)

	actorSoporte := auth.Identity{ID: soporte.ID, Role: auth.RoleSoporte}
	actorDesarrollo := auth.Identity{ID: desarrollo.ID, Role: auth.RoleDesarrollo}
	if _, err := servicio.Move(numero, repositories.StateResuelto, "Resuelto por Soporte", actorSoporte); err != nil {
		t.Fatalf("resolver el principal falló: %v", err)
	}

	resuelto := estadoInternoDePrueba(t, tx, interno.ID)
	if resuelto.State != repositories.StateResuelto {
		t.Fatalf("el interno quedó en %q; se esperaba resuelto", resuelto.State)
	}
	if resuelto.ResolutionKind == nil || *resuelto.ResolutionKind != ResolutionCierrePrincipal {
		t.Fatalf("el resultado del interno es %v; se esperaba cierre_principal", resuelto.ResolutionKind)
	}
	if resuelto.ResolvedAt == nil {
		t.Fatal("el interno resuelto no tiene resolved_at")
	}

	// Desarrollo reabre el interno: el principal debe seguir resuelto.
	if _, err := servicio.Move(interno.Number, repositories.StateEnProgreso, "", actorDesarrollo); err != nil {
		t.Fatalf("reabrir el interno falló: %v", err)
	}
	if estado := estadoPrincipalDePrueba(t, tx, principalID); estado != repositories.StateResuelto {
		t.Fatalf("el principal quedó en %q; debía seguir resuelto", estado)
	}
	reabierto := estadoInternoDePrueba(t, tx, interno.ID)
	if reabierto.ResolvedAt != nil || reabierto.ResolutionKind != nil {
		t.Fatalf("reabrir el interno no limpió resolución: %+v", reabierto)
	}

	// Con el interno otra vez abierto, el principal no se puede cerrar.
	if _, err := servicio.Move(numero, repositories.StateCerrado, "No debería", actorSoporte); !errors.Is(err, ErrCierreConInternoPendiente) {
		t.Fatalf("se esperaba cierre bloqueado y salió %v", err)
	}

	var resoluciones int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_history
		WHERE ticket_id = ? AND event = 'resuelto'`, principalID).Scan(&resoluciones).Error; err != nil {
		t.Fatalf("no se pudo contar el historial: %v", err)
	}
	if resoluciones == 0 {
		t.Fatal("el primer resuelto no quedó en el historial")
	}
}

// TestDevolverInternoRegistraResultado: «no es un cambio de código» resuelve el interno con resultado
// devuelto, exige comentario y devuelve el principal a en progreso si estaba escalado.
func TestDevolverInternoRegistraResultado(t *testing.T) {
	servicio, tx, _ := servicioDeCierre(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	soporte := crearCuentaParaComentario(t, tx, auth.RoleSoporte)
	desarrollo := crearCuentaParaComentario(t, tx, auth.RoleDesarrollo)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante, soporte.ID: soporte, desarrollo.ID: desarrollo})

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateEscalado, principalID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	interno := crearInternoDePrueba(t, tx, principalID, "INT-"+numero, repositories.StateEnProgreso, soporte.ID)
	actor := auth.Identity{ID: desarrollo.ID, Role: auth.RoleDesarrollo}

	if _, err := servicio.MoveWithResolution(interno.Number, repositories.StateResuelto, "", ResolutionDevuelto, actor); !errors.Is(err, ErrDevolucionSinComentario) {
		t.Fatalf("se esperaba ErrDevolucionSinComentario y salió %v", err)
	}
	if _, err := servicio.MoveWithResolution(interno.Number, repositories.StateResuelto, "No es un cambio de código", ResolutionDevuelto, actor); err != nil {
		t.Fatalf("devolver el interno falló: %v", err)
	}

	devuelto := estadoInternoDePrueba(t, tx, interno.ID)
	if devuelto.State != repositories.StateResuelto {
		t.Fatalf("el interno quedó en %q; se esperaba resuelto", devuelto.State)
	}
	if devuelto.ResolutionKind == nil || *devuelto.ResolutionKind != ResolutionDevuelto {
		t.Fatalf("el resultado del interno es %v; se esperaba devuelto", devuelto.ResolutionKind)
	}
	if estado := estadoPrincipalDePrueba(t, tx, principalID); estado != repositories.StateEnProgreso {
		t.Fatalf("el principal quedó en %q; se esperaba en progreso", estado)
	}

	var devoluciones int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_history
		WHERE internal_ticket_id = ? AND event = 'devuelto'`, interno.ID).Scan(&devoluciones).Error; err != nil {
		t.Fatalf("no se pudo contar el historial: %v", err)
	}
	if devoluciones != 1 {
		t.Fatalf("se esperaba una entrada devuelto y hubo %d", devoluciones)
	}
}

// TestResueltoDelPrincipalSoloCambiaManual: el principal resuelto no se mueve por el interno y
// tampoco admite resultados de resolución.
func TestResueltoDelPrincipalSoloCambiaManual(t *testing.T) {
	servicio, tx, _ := servicioDeCierre(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	soporte := crearCuentaParaComentario(t, tx, auth.RoleSoporte)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante, soporte.ID: soporte})

	if _, err := servicio.MoveWithResolution(numero, repositories.StateEnProgreso, "", ResolutionTrabajo, auth.Identity{ID: soporte.ID, Role: auth.RoleSoporte}); !errors.Is(err, ErrResolutionUnknown) {
		t.Fatalf("un resultado en el principal debía rechazarse y salió %v", err)
	}
	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateResuelto, principalID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	if _, err := servicio.Move(numero, repositories.StateEnProgreso, "", auth.Identity{ID: soporte.ID, Role: auth.RoleSoporte}); err != nil {
		t.Fatalf("la vuelta manual de resuelto a en progreso falló: %v", err)
	}
	if estado := estadoPrincipalDePrueba(t, tx, principalID); estado != repositories.StateEnProgreso {
		t.Fatalf("el principal quedó en %q", estado)
	}
}

// TestReclasificarCreaTicketNuevoYConservaElViejo: cambiar de tipo no renumera la fila vieja; crea
// otra fila con el número del tipo destino, la enlaza y deja el comentario privado.
func TestReclasificarCreaTicketNuevoYConservaElViejo(t *testing.T) {
	servicio, tx, _ := servicioDeCierre(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	adminCuenta := crearCuentaParaComentario(t, tx, auth.RoleSoporte)
	if err := tx.Exec(`UPDATE users SET is_admin = true WHERE id = ?`, adminCuenta.ID).Error; err != nil {
		t.Fatalf("no se pudo hacer administrador: %v", err)
	}
	admin := auth.Identity{ID: adminCuenta.ID, Role: auth.RoleSoporte, IsAdmin: true}
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante, adminCuenta.ID: adminCuenta})
	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateEnProgreso, principalID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	interno := crearInternoDePrueba(t, tx, principalID, "INT-"+numero, repositories.StateEnEspera, adminCuenta.ID)

	var sistemaID int64
	if err := tx.Raw(`SELECT id FROM systems WHERE normalized = 'general'`).Scan(&sistemaID).Error; err != nil || sistemaID == 0 {
		t.Fatalf("no se pudo leer el sistema General: %v", err)
	}
	nuevo, err := servicio.Reclassify(numero, ReclassifyInput{RequestType: "desarrollo", Reason: "Es una mejora", SystemID: &sistemaID}, admin)
	if err != nil {
		t.Fatalf("reclasificar falló: %v", err)
	}
	if nuevo.RequestType != "desarrollo" {
		t.Fatalf("tipo nuevo = %q", nuevo.RequestType)
	}
	if !strings.HasPrefix(nuevo.Number, "DEV-") {
		t.Fatalf("número nuevo = %q; se esperaba prefijo DEV", nuevo.Number)
	}
	if nuevo.PreviousTicket == nil || nuevo.PreviousTicket.Number != numero {
		t.Fatalf("el nuevo no apunta al anterior: %+v", nuevo.PreviousTicket)
	}
	var viejo struct {
		State          string
		Previous       *int64
		RequestType    string
		ReclassifiedTo *int64
	}
	if err := tx.Raw(`SELECT state, previous_ticket_id previous, request_type, (SELECT id FROM tickets WHERE previous_ticket_id = ?) reclassified_to FROM tickets WHERE id = ?`, principalID, principalID).Scan(&viejo).Error; err != nil {
		t.Fatalf("no se pudo leer el viejo: %v", err)
	}
	if viejo.State != repositories.StateCerrado || viejo.RequestType != "incidente" {
		t.Fatalf("el viejo quedó %+v", viejo)
	}
	if viejo.ReclassifiedTo == nil {
		t.Fatal("el viejo no apunta al nuevo")
	}
	internoFinal := estadoInternoDePrueba(t, tx, interno.ID)
	if internoFinal.State != repositories.StateResuelto || internoFinal.ResolutionKind == nil || *internoFinal.ResolutionKind != "reclasificado" {
		t.Fatalf("el interno no quedó reclasificado: %+v", internoFinal)
	}
	var comentario struct{ Body, Visibility string }
	if err := tx.Raw(`SELECT body, visibility FROM ticket_comments WHERE ticket_id = ? ORDER BY id LIMIT 1`, nuevo.ID).Scan(&comentario).Error; err != nil {
		t.Fatalf("no se pudo leer el comentario: %v", err)
	}
	if comentario.Visibility != "private" || !strings.Contains(comentario.Body, numero) || !strings.Contains(comentario.Body, "/tickets/"+numero) {
		t.Fatalf("comentario automático inesperado: %+v", comentario)
	}
}

// TestCrearDesarrolloNoCreaInternoYAsignaDesarrollo: el flujo directo no usa ticket interno.
type configuracionDePrueba struct{}

func (configuracionDePrueba) TicketSettings() (TicketSettings, error) {
	return TicketSettings{
		NumberPrefix: "CS", MainAssignment: AssignmentRoundRobin, MainNotification: NotifyAssigned,
		InternalAssignment: AssignmentRoundRobin, InternalNotification: NotifyAssigned,
	}, nil
}

func TestCrearDesarrolloNoCreaInternoYAsignaDesarrollo(t *testing.T) {
	servicio, tx, _ := servicioDeCierre(t)
	servicio.SetConfiguration(configuracionDePrueba{})
	solicitante := crearCuentaParaComentario(t, tx, auth.RoleUsuario)
	desarrollo := crearCuentaParaComentario(t, tx, auth.RoleDesarrollo)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante, desarrollo.ID: desarrollo})
	var sistemaID int64
	if err := tx.Raw(`SELECT id FROM systems WHERE normalized = 'general'`).Scan(&sistemaID).Error; err != nil || sistemaID == 0 {
		t.Fatalf("no se pudo leer el sistema General: %v", err)
	}
	resultado, err := servicio.Create(CreateInput{
		RequestType: "desarrollo", SystemID: &sistemaID, Subject: "Nueva pantalla", Description: "<p>Detalle</p>",
		Priority: "medium",
	}, auth.Identity{ID: solicitante.ID, Role: auth.RoleUsuario})
	if err != nil {
		t.Fatalf("crear Desarrollo falló: %v", err)
	}
	if resultado.Ticket.RequestType != "desarrollo" {
		t.Fatalf("tipo = %q", resultado.Ticket.RequestType)
	}
	if !strings.HasPrefix(resultado.Ticket.Number, "DEV-") {
		t.Fatalf("número = %q", resultado.Ticket.Number)
	}
	var internos int64
	if err := tx.Raw(`SELECT count(*) FROM internal_tickets WHERE ticket_id = (SELECT id FROM tickets WHERE number = ?)`, resultado.Ticket.Number).Scan(&internos).Error; err != nil {
		t.Fatalf("no se pudo contar internos: %v", err)
	}
	if internos != 0 {
		t.Fatalf("el ticket de Desarrollo creó %d internos", internos)
	}
	estado := estadoPrincipalDePrueba(t, tx, resultado.Ticket.ID)
	if estado != repositories.StateNuevo {
		t.Fatalf("estado inicial = %q", estado)
	}
}
