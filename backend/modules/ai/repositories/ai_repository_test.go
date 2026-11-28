package repositories

import (
	"testing"
	"time"

	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/database"
)

// The repository tests run **against the real database**, because what has to be checked here is
// the SQL: that requesting a field again rewrites its own row without losing the previous text,
// that the list is read in a batch, and that the catch-up leaves out whatever is in `error`.
//
// Everything is done **inside a transaction that is rolled back at the end**, so nothing remains in
// the database, and without a database at hand the tests **are skipped**: `go test ./...` must keep
// working for what does not need containers.

const (
	numberOfTest = "PRUEBA-AI-0001"
	otherNumber  = "PRUEBA-AI-0002"
	vecinoNumber = "PRUEBA-AI-0003"
)

func TestMarkPendingCreatesRowAndRewritesItWhenRequestedAgain(t *testing.T) {
	repositorio := repositorioOfTest(t)

	if err := repositorio.MarkPending(numberOfTest, KindSummary); err != nil {
		t.Fatalf("MarcarPendiente falló: %v", err)
	}

	fila := readFila(t, repositorio, numberOfTest, KindSummary)
	if fila.State != StatePending {
		t.Errorf("el estado es %q y se esperaba %q", fila.State, StatePending)
	}
	if fila.Attempts != 0 {
		t.Errorf("los intentos son %d y una petición nueva empieza en cero", fila.Attempts)
	}
	if fila.TextIs != nil || fila.TextIn != nil {
		t.Error("un campo pendiente no tiene texto que enseñar")
	}
	if fila.RequestedAt.IsZero() {
		t.Error("una petición tiene que quedar fechada")
	}

	// The summary is written and attempts are added, then it is requested again: the new request
	// **rewrites the same row** but keeps the old text while the new one is generated.
	if err := repositorio.SaveResult(numberOfTest, KindSummary, "Uno", "One", "modelo", time.Now()); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}
	if err := repositorio.UploadIntentos(numberOfTest, KindSummary); err != nil {
		t.Fatalf("SubirIntentos falló: %v", err)
	}
	if err := repositorio.MarkPending(numberOfTest, KindSummary); err != nil {
		t.Fatalf("MarcarPendiente falló: %v", err)
	}

	fila = readFila(t, repositorio, numberOfTest, KindSummary)
	if fila.State != StatePending {
		t.Errorf("el estado es %q y se esperaba %q", fila.State, StatePending)
	}
	if fila.Attempts != 0 {
		t.Errorf("los intentos son %d y volver a pedirlo los pone a cero", fila.Attempts)
	}
	if text(fila.TextIs) != "Uno" || text(fila.TextIn) != "One" || text(fila.Model) != "modelo" || fila.GeneratedAt == nil {
		t.Error("el resumen anterior debe seguir visible mientras llega el nuevo")
	}

	if filas := countFilas(t, repositorio, numberOfTest); filas != 1 {
		t.Errorf("hay %d filas de ese ticket y tiene que haber una por campo: el campo se reescribe", filas)
	}
}

func TestOldGenerationCannotOverwriteCurrent(t *testing.T) {
	repositorio := repositorioOfTest(t)

	first, err := repositorio.MarkPendingWithGeneracion(numberOfTest, KindSummary)
	if err != nil {
		t.Fatal(err)
	}
	segunda, err := repositorio.MarkPendingWithGeneracion(numberOfTest, KindSummary)
	if err != nil {
		t.Fatal(err)
	}
	if segunda <= first {
		t.Fatalf("la revisión no avanzó: primera=%d segunda=%d", first, segunda)
	}

	guardado, err := repositorio.SaveResultIfCurrent(numberOfTest, KindSummary, first, "Viejo", "Old", "modelo", time.Now())
	if err != nil || guardado {
		t.Fatalf("la revisión antigua pudo guardar: guardado=%v err=%v", guardado, err)
	}
	guardado, err = repositorio.SaveResultIfCurrent(numberOfTest, KindSummary, segunda, "Nuevo", "New", "modelo", time.Now())
	if err != nil || !guardado {
		t.Fatalf("la revisión vigente no guardó: guardado=%v err=%v", guardado, err)
	}

	fila := readFila(t, repositorio, numberOfTest, KindSummary)
	if text(fila.TextIs) != "Nuevo" || fila.Generation != segunda {
		t.Fatalf("quedó un resultado incorrecto: %+v", fila)
	}
}

func TestRecoveryIsUniqueAndInvalidatesFailedWork(t *testing.T) {
	repositorio := repositorioOfTest(t)
	generacion, err := repositorio.MarkPendingWithGeneracion(numberOfTest, KindSummary)
	if err != nil {
		t.Fatal(err)
	}
	noBefore := time.Now().Add(time.Minute)
	nueva, preparada, err := repositorio.PrepararRecuperacion(numberOfTest, KindSummary, generacion, noBefore)
	if err != nil || !preparada || nueva <= generacion {
		t.Fatalf("no se preparó la recuperación: nueva=%d preparada=%v err=%v", nueva, preparada, err)
	}
	if _, repetida, err := repositorio.PrepararRecuperacion(numberOfTest, KindSummary, nueva, noBefore); err != nil || repetida {
		t.Fatalf("se permitió un segundo ciclo: preparada=%v err=%v", repetida, err)
	}

	fila := readFila(t, repositorio, numberOfTest, KindSummary)
	if fila.RecoveryCount != 1 || fila.RetryAt == nil || fila.Generation != nueva {
		t.Fatalf("la recuperación no quedó persistida: %+v", fila)
	}
}

func TestSaveResultStoresBothTextsAndModel(t *testing.T) {
	repositorio := repositorioOfTest(t)

	generado := time.Now().Truncate(time.Millisecond)

	if err := repositorio.SaveResult(numberOfTest, KindLastAction, "Se pidió una captura.", "A screenshot was requested.", "qwen2.5-1.5b-instruct", generado); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}

	fila := readFila(t, repositorio, numberOfTest, KindLastAction)
	if fila.State != StateReady {
		t.Errorf("el estado es %q y se esperaba %q", fila.State, StateReady)
	}
	if text(fila.TextIs) != "Se pidió una captura." || text(fila.TextIn) != "A screenshot was requested." {
		t.Errorf("las dos redacciones tienen que estar en la misma fila: es=%q en=%q", text(fila.TextIs), text(fila.TextIn))
	}
	if text(fila.Model) != "qwen2.5-1.5b-instruct" {
		t.Errorf("el modelo guardado es %q", text(fila.Model))
	}
	if fila.GeneratedAt == nil || !fila.GeneratedAt.Equal(generado) {
		t.Error("la fecha de generación no se guardó")
	}
	if fila.ErrorKey != nil {
		t.Errorf("un resumen listo no lleva clave de error, y lleva %q", text(fila.ErrorKey))
	}
	if fila.ContextVersion != SummaryContextVersion {
		t.Errorf("la versión del contexto es %d y se esperaba %d", fila.ContextVersion, SummaryContextVersion)
	}
}

func TestMarkErrorAndWithoutEngineStoreTheirKeyAndAreNotConfused(t *testing.T) {
	repositorio := repositorioOfTest(t)

	// The two failures are different and are stored differently: one is the model's fault and the
	// other is that the container is down (docs/modules/ai.md, decision 8).
	if err := repositorio.MarkError(numberOfTest, KindSummary, "ai.invalid"); err != nil {
		t.Fatalf("MarcarError falló: %v", err)
	}
	if err := repositorio.MarkWithoutEngine(otherNumber, KindSummary, "ai.unavailable"); err != nil {
		t.Fatalf("MarcarSinMotor falló: %v", err)
	}

	inError := readFila(t, repositorio, numberOfTest, KindSummary)
	if inError.State != StateError || text(inError.ErrorKey) != "ai.invalid" {
		t.Errorf("el campo quedó en %q con la clave %q", inError.State, text(inError.ErrorKey))
	}

	withoutEngine := readFila(t, repositorio, otherNumber, KindSummary)
	if withoutEngine.State != StateWithoutEngine || text(withoutEngine.ErrorKey) != "ai.unavailable" {
		t.Errorf("el campo quedó en %q con la clave %q", withoutEngine.State, text(withoutEngine.ErrorKey))
	}
}

func TestMarkErrorPreservesTheLastSummaryValid(t *testing.T) {
	repositorio := repositorioOfTest(t)
	generado := time.Now().Truncate(time.Millisecond)
	if err := repositorio.SaveResult(numberOfTest, KindSummary, "Resumen anterior", "Previous summary", "modelo", generado); err != nil {
		t.Fatal(err)
	}
	if err := repositorio.MarkError(numberOfTest, KindSummary, "ai.invalid"); err != nil {
		t.Fatal(err)
	}

	fila := readFila(t, repositorio, numberOfTest, KindSummary)
	if fila.State != StateError || text(fila.TextIs) != "Resumen anterior" || text(fila.TextIn) != "Previous summary" {
		t.Fatalf("el fallo debe conservar el resultado anterior: %+v", fila)
	}
}

func TestUploadAttemptsAddsOneAndDoesNotBreakWithoutRow(t *testing.T) {
	repositorio := repositorioOfTest(t)

	if err := repositorio.MarkPending(numberOfTest, KindSummary); err != nil {
		t.Fatalf("MarcarPendiente falló: %v", err)
	}

	for i := 0; i < 3; i++ {
		if err := repositorio.UploadIntentos(numberOfTest, KindSummary); err != nil {
			t.Fatalf("SubirIntentos falló: %v", err)
		}
	}

	if intentos := readFila(t, repositorio, numberOfTest, KindSummary).Attempts; intentos != 3 {
		t.Errorf("el contador de intentos quedó en %d y se esperaba 3", intentos)
	}

	// A field with no row cannot invent one: the counter goes with the row.
	if err := repositorio.UploadIntentos(vecinoNumber, KindSummary); err != nil {
		t.Fatalf("SubirIntentos sin fila devolvió un error: %v", err)
	}
	if filas := countFilas(t, repositorio, vecinoNumber); filas != 0 {
		t.Errorf("se crearon %d filas al contar un intento que no era de nadie", filas)
	}
}

func TestByNumbersFetchesSeveralTicketsAtOnce(t *testing.T) {
	repositorio := repositorioOfTest(t)

	if err := repositorio.SaveResult(numberOfTest, KindSummary, "Uno", "One", "modelo", time.Now()); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}
	if err := repositorio.SaveResult(numberOfTest, KindLastAction, "Dos", "Two", "modelo", time.Now()); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}
	if err := repositorio.SaveResult(otherNumber, KindSummary, "Tres", "Three", "modelo", time.Now()); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}
	// The neighbor is not requested: it cannot appear in the response.
	if err := repositorio.SaveResult(vecinoNumber, KindSummary, "Cuatro", "Four", "modelo", time.Now()); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}

	filas, err := repositorio.ByNumbers([]string{numberOfTest, otherNumber})
	if err != nil {
		t.Fatalf("PorNumeros falló: %v", err)
	}

	if len(filas) != 3 {
		t.Fatalf("se leyeron %d filas y se esperaban 3 (los dos campos de un ticket y uno del otro)", len(filas))
	}

	for _, fila := range filas {
		if fila.TicketNumber == vecinoNumber {
			t.Error("salió un ticket que no se pidió")
		}
	}

	// With no numbers nothing is queried.
	if vacias, err := repositorio.ByNumbers(nil); err != nil || len(vacias) != 0 {
		t.Errorf("sin números la consulta trae %d filas (err=%v)", len(vacias), err)
	}
}

func TestPendingLeavesOutErrorsAndExhaustedAttempts(t *testing.T) {
	repositorio := repositorioOfTest(t)

	// What is resumed: what was left unfinished and what did not exhaust its attempts.
	if err := repositorio.MarkPending(numberOfTest, KindSummary); err != nil {
		t.Fatalf("MarcarPendiente falló: %v", err)
	}
	if err := repositorio.MarkWithoutEngine(otherNumber, KindSummary, "ai.unavailable"); err != nil {
		t.Fatalf("MarcarSinMotor falló: %v", err)
	}
	if err := repositorio.UploadIntentos(otherNumber, KindSummary); err != nil {
		t.Fatalf("SubirIntentos falló: %v", err)
	}

	// What is not resumed: a response that was not valid, a downed engine that already exhausted
	// its attempts, and an already written summary.
	if err := repositorio.MarkError(vecinoNumber, KindSummary, "ai.invalid"); err != nil {
		t.Fatalf("MarcarError falló: %v", err)
	}
	if err := repositorio.MarkWithoutEngine("PRUEBA-AI-0004", KindSummary, "ai.unavailable"); err != nil {
		t.Fatalf("MarcarSinMotor falló: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := repositorio.UploadIntentos("PRUEBA-AI-0004", KindSummary); err != nil {
			t.Fatalf("SubirIntentos falló: %v", err)
		}
	}
	if err := repositorio.SaveResult("PRUEBA-AI-0005", KindSummary, "Cinco", "Five", "modelo", time.Now()); err != nil {
		t.Fatalf("GuardarResultado falló: %v", err)
	}

	// **The 3 is the attempt cap, not a row cap**: `Pending` returns the unfinished fields of
	// **the whole installation**, and the development database has summaries of real tickets.
	pending, err := repositorio.Pending(3)
	if err != nil {
		t.Fatalf("Pendientes falló: %v", err)
	}

	byNumber := make(map[string]string, len(pending))
	for _, fila := range pending {
		byNumber[fila.TicketNumber] = fila.State
	}

	// **And only the numbers from this test are counted**: the application's are none of its
	// business, and counting all of them made the test fail depending on what was happening in the
	// environment —creating a ticket through the API leaves two fields in `pending` for a few
	// seconds—, which is a failure of the test and not of the code (finding of 2026-09-27).
	mios := []string{numberOfTest, otherNumber, vecinoNumber, "PRUEBA-AI-0004", "PRUEBA-AI-0005"}
	retomados := 0
	for _, number := range mios {
		if _, there_is := byNumber[number]; there_is {
			retomados++
		}
	}
	if retomados != 2 {
		t.Fatalf("se retoman %d campos de esta prueba y se esperaban 2: %v", retomados, byNumber)
	}

	if byNumber[numberOfTest] != StatePending {
		t.Errorf("el campo pendiente no entra en la puesta al día: %v", byNumber)
	}
	if byNumber[otherNumber] != StateWithoutEngine {
		t.Errorf("el campo con pocos intentos no entra en la puesta al día: %v", byNumber)
	}
	for _, number := range []string{vecinoNumber, "PRUEBA-AI-0004", "PRUEBA-AI-0005"} {
		if _, there_is := byNumber[number]; there_is {
			t.Errorf("el campo %s no puede retomarse solo: %v", number, byNumber)
		}
	}
}

// ============================================================================
// Helpers
// ============================================================================

// repositorioOfTest opens the project database and returns the repository working inside a
// transaction that is rolled back when the test ends.
func repositorioOfTest(t *testing.T) *AIRepository {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Skip("sin configuración de base de datos: " + err.Error())
	}

	db, err := database.Connect(cfg)
	if err != nil {
		t.Skip("la base de datos no responde: " + err.Error())
	}

	tx := db.Begin()
	if tx.Error != nil {
		t.Skip("no se pudo abrir la transacción: " + tx.Error.Error())
	}

	if !tx.Migrator().HasTable(&AIInsight{}) {
		_ = tx.Rollback()
		t.Skip("la tabla ai_insights no está en esta base: aplica backend/migrations/v1.0.sql")
	}

	t.Cleanup(func() {
		_ = tx.Rollback()

		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	return NewAIRepository(tx)
}

func readFila(t *testing.T, repositorio *AIRepository, number, kind string) AIInsight {
	t.Helper()

	var filas []AIInsight
	if err := repositorio.db.Where("ticket_number = ? AND kind = ?", number, kind).Find(&filas).Error; err != nil {
		t.Fatalf("no se pudo leer la fila: %v", err)
	}
	if len(filas) != 1 {
		t.Fatalf("hay %d filas de %s/%s y tiene que haber una", len(filas), number, kind)
	}

	return filas[0]
}

func countFilas(t *testing.T, repositorio *AIRepository, number string) int64 {
	t.Helper()

	var total int64
	if err := repositorio.db.Model(&AIInsight{}).Where("ticket_number = ?", number).Count(&total).Error; err != nil {
		t.Fatalf("no se pudieron contar las filas: %v", err)
	}

	return total
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
