// Package services contains the operational reporting rules.
package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"catalina-support/backend/shared/auth"
)

var ErrForbidden = errors.New("auth.forbidden")

type Thresholds struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
}

type Filters struct {
	From, To                           time.Time
	Type, State, Priority, RequestType string
	Snapshot                           bool
	General                            bool
	DevelopmentScope                   bool
}

type Row struct {
	Number                    string     `json:"number"`
	Type                      string     `json:"type"`
	RequestType               string     `json:"requestType"`
	Priority                  string     `json:"priority"`
	State                     string     `json:"state"`
	Subject                   string     `json:"subject"`
	Category                  string     `json:"category"`
	Assignee                  string     `json:"assignee"`
	CreatedAt                 time.Time  `json:"createdAt"`
	UpdatedAt                 time.Time  `json:"updatedAt"`
	FirstResponseAt           *time.Time `json:"firstResponseAt"`
	FirstResolutionAt         *time.Time `json:"firstResolutionAt"`
	ClosedAt                  *time.Time `json:"closedAt"`
	AgeMinutes                int64      `json:"ageMinutes"`
	Reopens                   int        `json:"reopens"`
	ResolutionKind            string     `json:"resolutionKind,omitempty"`
	FirstSLASeconds           *int64     `gorm:"column:first_resolution_sla_seconds" json:"-"`
	FirstSLAActiveSeconds     *int64     `gorm:"column:first_resolution_active_seconds" json:"-"`
	FirstSLAOvertimeSeconds   *int64     `gorm:"column:first_resolution_overtime_seconds" json:"-"`
	FirstSLAMet               *bool      `gorm:"column:first_resolution_met" json:"-"`
	ClosureSLASeconds         *int64     `gorm:"column:closure_sla_seconds" json:"-"`
	ClosureSLAActiveSeconds   *int64     `gorm:"column:closure_active_seconds" json:"-"`
	ClosureSLAOvertimeSeconds *int64     `gorm:"column:closure_overtime_seconds" json:"-"`
	ClosureSLAMet             *bool      `gorm:"column:closure_met" json:"-"`
}

type Source interface {
	Rows(Filters) ([]Row, error)
	Thresholds() (Thresholds, error)
}

type Service struct {
	source Source
	now    func() time.Time
}

func NewService(source Source) *Service { return &Service{source: source, now: time.Now} }

type Metric struct {
	Value     float64 `json:"value"`
	Previous  float64 `json:"previous"`
	Available bool    `json:"available"`
}
type Point struct {
	Key       string `json:"key"`
	Value     int    `json:"value"`
	Secondary int    `json:"secondary,omitempty"`
}
type SlaCompliance struct {
	Within                 int     `json:"within"`
	Outside                int     `json:"outside"`
	Percent                float64 `json:"percent"`
	Available              bool    `json:"available"`
	AverageActiveMinutes   Metric  `json:"averageActiveMinutes"`
	AverageOvertimeMinutes Metric  `json:"averageOvertimeMinutes"`
}

type Summary struct {
	Open                        Metric        `json:"open"`
	OpenCritical                Metric        `json:"openCritical"`
	Overdue                     Metric        `json:"overdue"`
	AverageFirstResponseMinutes Metric        `json:"averageFirstResponseMinutes"`
	AverageResolutionMinutes    Metric        `json:"averageResolutionMinutes"`
	Reopens                     Metric        `json:"reopens"`
	SlaFirstResolution          SlaCompliance `json:"slaFirstResolution"`
	SlaClosure                  SlaCompliance `json:"slaClosure"`
	Unanswered                  int           `json:"unanswered"`
	ReturnedToSupport           int           `json:"returnedToSupport"`
	CreatedClosed               []Point       `json:"createdClosed"`
	ByState                     []Point       `json:"byState"`
	ByPriority                  []Point       `json:"byPriority"`
	ByCategory                  []Point       `json:"byCategory"`
	ByAssignee                  []Point       `json:"byAssignee"`
	ByRequestType               []Point       `json:"byRequestType"`
	Grouping                    string        `json:"grouping"`
	Thresholds                  Thresholds    `json:"thresholds"`
}

func (s *Service) allowed(identity auth.Identity) bool {
	return identity.IsAdministrator() || identity.Role == auth.RoleSupport || identity.Role == auth.RoleDevelopment
}
func scope(filters Filters, identity auth.Identity) Filters {
	if identity.IsAdministrator() {
		return filters
	}
	switch identity.Role {
	case auth.RoleDevelopment:
		// Development sees its Development tickets and Incident internals.
		filters.DevelopmentScope = true
	case auth.RoleSupport:
		// Support does not see the Development flow.
		filters.RequestType = "incident"
	}
	return filters
}

func (s *Service) Summary(filters Filters, identity auth.Identity) (Summary, error) {
	if !s.allowed(identity) {
		return Summary{}, ErrForbidden
	}
	filters = scope(filters, identity)
	filters.Snapshot = true
	rows, err := s.source.Rows(filters)
	if err != nil {
		return Summary{}, err
	}
	duration := filters.To.Sub(filters.From)
	previous := filters
	previous.To = filters.From
	previous.From = filters.From.Add(-duration)
	previousRows, err := s.source.Rows(previous)
	if err != nil {
		return Summary{}, err
	}
	thresholds, err := s.source.Thresholds()
	if err != nil {
		return Summary{}, err
	}
	current := aggregate(rows, thresholds, filters.From, filters.To, s.now())
	prior := aggregate(previousRows, thresholds, previous.From, previous.To, s.now())
	current.Open.Previous = prior.Open.Value
	current.OpenCritical.Previous = prior.OpenCritical.Value
	current.Overdue.Previous = prior.Overdue.Value
	current.AverageFirstResponseMinutes.Previous = prior.AverageFirstResponseMinutes.Value
	current.AverageResolutionMinutes.Previous = prior.AverageResolutionMinutes.Value
	current.Reopens.Previous = prior.Reopens.Value
	return current, nil
}

func aggregate(rows []Row, thresholds Thresholds, from, to, now time.Time) Summary {
	result := Summary{Thresholds: thresholds, CreatedClosed: []Point{}, ByState: []Point{}, ByPriority: []Point{}, ByCategory: []Point{}, ByAssignee: []Point{}, ByRequestType: []Point{}}
	days := to.Sub(from).Hours() / 24
	if days <= 31 {
		result.Grouping = "day"
	} else {
		result.Grouping = "week"
	}
	state, priority, category, assignee, requestType := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	created, closed := map[string]*Point{}, map[string]*Point{}
	var firstTotal, resolutionTotal float64
	var firstCount, resolutionCount int
	var firstActiveTotal, firstOvertimeTotal, closureActiveTotal, closureOvertimeTotal float64
	var firstWithin, firstOutside, closureWithin, closureOutside int
	var firstSLACount, closureSLACount int
	for _, row := range rows {
		open := row.State != "closed"
		if open {
			result.Open.Value++
			result.Open.Available = true
			if row.Priority == "critical" {
				result.OpenCritical.Value++
				result.OpenCritical.Available = true
			}
		}
		if open && row.AgeMinutes > int64(thresholdFor(row.Priority, thresholds))*60 {
			result.Overdue.Value++
			result.Overdue.Available = true
		}
		createdInPeriod := !row.CreatedAt.Before(from) && row.CreatedAt.Before(to)
		if createdInPeriod && row.FirstResponseAt != nil {
			firstTotal += row.FirstResponseAt.Sub(row.CreatedAt).Minutes()
			firstCount++
		} else if createdInPeriod {
			result.Unanswered++
		}
		if row.FirstResolutionAt != nil && !row.FirstResolutionAt.Before(from) && row.FirstResolutionAt.Before(to) {
			if row.Type == "internal" && row.ResolutionKind == "returned" {
				result.ReturnedToSupport++
			}
			// An internal ticket returned or resolved only because the main ticket was resolved is
			// not Development work: it does not count toward average resolution time.
			if row.Type != "internal" || (row.ResolutionKind != "returned" && row.ResolutionKind != "main_closure") {
				resolutionTotal += row.FirstResolutionAt.Sub(row.CreatedAt).Minutes()
				resolutionCount++
			}
		}
		if row.FirstResolutionAt != nil && !row.FirstResolutionAt.Before(from) && row.FirstResolutionAt.Before(to) && row.FirstSLAMet != nil {
			if *row.FirstSLAMet {
				firstWithin++
			} else {
				firstOutside++
			}
			firstSLACount++
			if row.FirstSLAActiveSeconds != nil {
				firstActiveTotal += float64(*row.FirstSLAActiveSeconds) / 60
			}
			if row.FirstSLAOvertimeSeconds != nil {
				firstOvertimeTotal += float64(*row.FirstSLAOvertimeSeconds) / 60
			}
		}
		if row.ClosedAt != nil && !row.ClosedAt.Before(from) && row.ClosedAt.Before(to) && row.ClosureSLAMet != nil {
			if *row.ClosureSLAMet {
				closureWithin++
			} else {
				closureOutside++
			}
			closureSLACount++
			if row.ClosureSLAActiveSeconds != nil {
				closureActiveTotal += float64(*row.ClosureSLAActiveSeconds) / 60
			}
			if row.ClosureSLAOvertimeSeconds != nil {
				closureOvertimeTotal += float64(*row.ClosureSLAOvertimeSeconds) / 60
			}
		}
		result.Reopens.Value += float64(row.Reopens)
		result.Reopens.Available = true
		state[row.State]++
		priority[row.Priority]++
		requestType[blank(row.RequestType, "incident")]++
		category[blank(row.Category, "other")]++
		if open {
			assignee[blank(row.Assignee, "unassigned")]++
		}
		if createdInPeriod {
			key := periodKey(row.CreatedAt, result.Grouping)
			p := created[key]
			if p == nil {
				p = &Point{Key: key}
				created[key] = p
			}
			p.Value++
		}
		if row.ClosedAt != nil && !row.ClosedAt.Before(from) && row.ClosedAt.Before(to) {
			key := periodKey(*row.ClosedAt, result.Grouping)
			p := closed[key]
			if p == nil {
				p = &Point{Key: key}
				closed[key] = p
			}
			p.Secondary++
		}
	}
	result.Open.Available = true
	result.OpenCritical.Available = true
	result.Overdue.Available = true
	if firstCount > 0 {
		result.AverageFirstResponseMinutes = Metric{Value: firstTotal / float64(firstCount), Available: true}
	}
	if resolutionCount > 0 {
		result.AverageResolutionMinutes = Metric{Value: resolutionTotal / float64(resolutionCount), Available: true}
	}
	result.SlaFirstResolution = slaCompliance(firstWithin, firstOutside, firstActiveTotal, firstOvertimeTotal, firstSLACount)
	result.SlaClosure = slaCompliance(closureWithin, closureOutside, closureActiveTotal, closureOvertimeTotal, closureSLACount)
	result.ByState = points(state, 0)
	result.ByPriority = points(priority, 0)
	result.ByCategory = points(category, 10)
	result.ByAssignee = points(assignee, 0)
	result.ByRequestType = points(requestType, 0)
	keys := map[string]bool{}
	for k := range created {
		keys[k] = true
	}
	for k := range closed {
		keys[k] = true
	}
	ordered := make([]string, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	for _, k := range ordered {
		p := Point{Key: k}
		if created[k] != nil {
			p.Value = created[k].Value
		}
		if closed[k] != nil {
			p.Secondary = closed[k].Secondary
		}
		result.CreatedClosed = append(result.CreatedClosed, p)
	}
	return result
}
func slaCompliance(within, outside int, activeTotal, overtimeTotal float64, count int) SlaCompliance {
	result := SlaCompliance{Within: within, Outside: outside}
	if within+outside > 0 {
		result.Percent = float64(within) / float64(within+outside) * 100
		result.Available = true
	}
	if count > 0 {
		result.AverageActiveMinutes = Metric{Value: activeTotal / float64(count), Available: true}
		result.AverageOvertimeMinutes = Metric{Value: overtimeTotal / float64(count), Available: true}
	}
	return result
}

func thresholdFor(priority string, t Thresholds) int {
	switch priority {
	case "critical":
		return t.Critical
	case "high":
		return t.High
	case "low":
		return t.Low
	default:
		return t.Medium
	}
}
func blank(v, f string) string {
	if strings.TrimSpace(v) == "" {
		return f
	}
	return v
}
func periodKey(t time.Time, g string) string {
	if g == "week" {
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	}
	return t.Format("2006-01-02")
}
func points(values map[string]int, limit int) []Point {
	out := make([]Point, 0, len(values))
	for k, v := range values {
		out = append(out, Point{Key: k, Value: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value == out[j].Value {
			return out[i].Key < out[j].Key
		}
		return out[i].Value > out[j].Value
	})
	if limit > 0 && len(out) > limit {
		other := 0
		for _, p := range out[limit:] {
			other += p.Value
		}
		out = append(out[:limit], Point{Key: "other", Value: other})
	}
	return out
}

func human(minutes int64, language string) string {
	h := minutes / 60
	m := minutes % 60
	if language == "es" {
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}
