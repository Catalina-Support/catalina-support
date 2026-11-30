package services

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"catalina-support/backend/shared/auth"
)

type sourceStub struct {
	rows    []Row
	filters []Filters
}

func (s *sourceStub) Rows(f Filters) ([]Row, error) {
	s.filters = append(s.filters, f)
	return s.rows, nil
}
func (s *sourceStub) Thresholds() (Thresholds, error) {
	return Thresholds{Critical: 4, High: 24, Medium: 72, Low: 120}, nil
}

func TestDeveloperIsRestrictedToInternalTickets(t *testing.T) {
	source := &sourceStub{}
	service := NewService(source)
	_, err := service.Summary(Filters{From: time.Now().Add(-time.Hour), To: time.Now()}, auth.Identity{Role: auth.RoleDevelopment})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range source.filters {
		if !f.DevelopmentScope {
			t.Fatalf("developer scope = %+v", f)
		}
	}
}
func TestUserCannotReadDashboard(t *testing.T) {
	service := NewService(&sourceStub{})
	_, err := service.Summary(Filters{}, auth.Identity{Role: auth.RoleUser})
	if err != ErrForbidden {
		t.Fatalf("error = %v", err)
	}
}
func TestSummaryDoesNotTurnMissingDurationsIntoZero(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	source := &sourceStub{rows: []Row{{Number: "CS-1", State: "new", Priority: "critical", CreatedAt: now.Add(-5 * time.Hour), UpdatedAt: now, AgeMinutes: 300}}}
	service := NewService(source)
	service.now = func() time.Time { return now }
	v, err := service.Summary(Filters{From: now.Add(-24 * time.Hour), To: now}, auth.Identity{Role: auth.RoleSupport})
	if err != nil {
		t.Fatal(err)
	}
	if v.Overdue.Value != 1 || v.Unanswered != 1 || v.AverageFirstResponseMinutes.Available {
		t.Fatalf("unexpected summary: %+v", v)
	}
	if v.CreatedClosed == nil || v.ByRequestType == nil {
		t.Fatalf("las series vacías deben viajar como listas, no como null: %+v", v)
	}
}
func TestXLSXContainsSixLocalizedAggregateSheets(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	source := &sourceStub{rows: []Row{{Number: "=cmd", Subject: "+formula", State: "new", Priority: "medium", Category: "Software", Assignee: "Ada", CreatedAt: now.Add(-time.Hour), UpdatedAt: now}}}
	service := NewService(source)
	var out bytes.Buffer
	if err := service.XLSX(&out, Filters{From: now.Add(-24 * time.Hour), To: now.Add(time.Hour)}, auth.Identity{Role: auth.RoleSupport}, "es", "America/Guayaquil"); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, file := range reader.File {
		opened, openErr := file.Open()
		if openErr != nil {
			t.Fatal(openErr)
		}
		body, readErr := io.ReadAll(opened)
		_ = opened.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[file.Name] = string(body)
	}
	workbook := files["xl/workbook.xml"]
	for _, name := range []string{"Resumen", "Serie temporal", "Estado", "Prioridad", "Categoría", "Responsable"} {
		if !strings.Contains(workbook, `name="`+name+`"`) {
			t.Fatalf("missing sheet %q in %s", name, workbook)
		}
	}
	if len(files) < 11 || !strings.Contains(files["xl/worksheets/sheet2.xml"], `state="frozen"`) || !strings.Contains(files["xl/worksheets/sheet2.xml"], "<autoFilter") {
		t.Fatalf("workbook formatting is incomplete")
	}
	for _, body := range files {
		if strings.Contains(body, "=cmd") || strings.Contains(body, "+formula") {
			t.Fatalf("individual ticket data leaked into aggregate workbook")
		}
	}
}

func TestSummaryCountsSlaMilestonesAndAverages(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	resolved := now.Add(-2 * time.Hour)
	closed := now.Add(-time.Hour)
	firstActive := int64(4 * 3600)
	firstSla := int64(8 * 3600)
	firstOvertime := int64(0)
	closureActive := int64(9 * 3600)
	closureSla := int64(8 * 3600)
	closureOvertime := int64(3600)
	firstMet := true
	closureMet := false
	rows := []Row{
		{Number: "CS-1", State: "closed", Priority: "high", CreatedAt: now.Add(-5 * time.Hour), UpdatedAt: now, FirstResolutionAt: &resolved, ClosedAt: &closed,
			FirstSLASeconds: &firstSla, FirstSLAActiveSeconds: &firstActive, FirstSLAOvertimeSeconds: &firstOvertime, FirstSLAMet: &firstMet,
			ClosureSLASeconds: &closureSla, ClosureSLAActiveSeconds: &closureActive, ClosureSLAOvertimeSeconds: &closureOvertime, ClosureSLAMet: &closureMet},
	}
	service := NewService(&sourceStub{rows: rows})
	service.now = func() time.Time { return now }
	summary, err := service.Summary(Filters{From: now.Add(-24 * time.Hour), To: now}, auth.Identity{Role: auth.RoleSupport})
	if err != nil {
		t.Fatal(err)
	}
	if summary.SlaFirstResolution.Within != 1 || summary.SlaFirstResolution.Outside != 0 || summary.SlaFirstResolution.Percent != 100 {
		t.Fatalf("primer hito = %+v", summary.SlaFirstResolution)
	}
	if summary.SlaClosure.Within != 0 || summary.SlaClosure.Outside != 1 {
		t.Fatalf("cierre = %+v", summary.SlaClosure)
	}
	if summary.SlaFirstResolution.AverageActiveMinutes.Value != 240 {
		t.Fatalf("tiempo activo medio = %+v", summary.SlaFirstResolution.AverageActiveMinutes)
	}
	if summary.SlaClosure.AverageOvertimeMinutes.Value != 60 {
		t.Fatalf("exceso medio = %+v", summary.SlaClosure.AverageOvertimeMinutes)
	}
}

func TestTimelineUsesDaysThroughThirtyOneDaysAndWeeksAfter(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := aggregate(nil, Thresholds{}, from, from.AddDate(0, 0, 31), from).Grouping; got != "day" {
		t.Fatalf("31 days grouped as %q", got)
	}
	if got := aggregate(nil, Thresholds{}, from, from.AddDate(0, 0, 32), from).Grouping; got != "week" {
		t.Fatalf("32 days grouped as %q", got)
	}
}

func TestReturnedInternalsDoNotCountTosDevelopmentResolution(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	resolvedAt := now.Add(-time.Hour)
	rows := []Row{
		{Number: "INT-1", Type: "internal", State: "resolved", Priority: "medium", CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now, FirstResolutionAt: &resolvedAt, ResolutionKind: "work"},
		{Number: "INT-2", Type: "internal", State: "resolved", Priority: "medium", CreatedAt: now.Add(-5 * time.Hour), UpdatedAt: now, FirstResolutionAt: &resolvedAt, ResolutionKind: "returned"},
		{Number: "INT-3", Type: "internal", State: "resolved", Priority: "medium", CreatedAt: now.Add(-5 * time.Hour), UpdatedAt: now, FirstResolutionAt: &resolvedAt, ResolutionKind: "main_closure"},
	}
	service := NewService(&sourceStub{rows: rows})
	service.now = func() time.Time { return now }
	summary, err := service.Summary(Filters{From: now.Add(-24 * time.Hour), To: now}, auth.Identity{Role: auth.RoleSupport})
	if err != nil {
		t.Fatal(err)
	}
	if summary.ReturnedToSupport != 1 {
		t.Fatalf("devueltos = %d, se esperaba 1", summary.ReturnedToSupport)
	}
	if !summary.AverageResolutionMinutes.Available || summary.AverageResolutionMinutes.Value != 60 {
		t.Fatalf("resolución media = %+v, se esperaba sólo los 60 minutos del trabajo", summary.AverageResolutionMinutes)
	}
}
