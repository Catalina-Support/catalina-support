package services

import (
	"errors"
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
