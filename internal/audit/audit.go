// Package audit: проверка сайта снаружи - то, что видит любой посетитель или бот. Решения - чистые
// функции от собранных фактов (заголовки, куки, ответы путей), сеть - в collect.go.
package audit

import (
	"cmp"
	"slices"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/report"
)

// Finding: что не так, почему это плохо и что сделать.
type Finding = report.Finding

// Report: итог проверки одного сайта.
type Report struct {
	Target   string    `json:"target"`
	Final    string    `json:"final"`
	Status   int       `json:"status"`
	Findings []Finding `json:"findings"`
	Checked  []string  `json:"checked"`
	// Guard: вместо сайта ответила его защита от роботов, сам он не проверен.
	Guard *guard.Seen `json:"guard,omitempty"`
}

// Verdict: худший уровень находок; без находок и с одними сведениями - OK, а если сайта не видели - Info.
func (r *Report) Verdict() level.Level {
	v := level.OK
	if r.Guard != nil {
		v = level.Info
	}
	for _, f := range r.Findings {
		v = max(v, f.Level)
	}
	return v
}

// sortFindings: худшие сверху, внутри уровня - в порядке проверок.
func sortFindings(f []Finding) {
	slices.SortStableFunc(f, func(a, b Finding) int { return cmp.Compare(b.Level, a.Level) })
}
