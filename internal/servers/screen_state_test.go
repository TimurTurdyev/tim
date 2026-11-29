package servers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Итог сервера сходится со строками: чего сервер не отдал, то не проверено, а пустой отчет - не "замечаний нет".
func TestStateSummary(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	for name, c := range map[string]struct {
		r    srvinfo.Report
		want string
	}{
		"пустой":     {srvinfo.Report{}, "состояние неизвестно"},
		"без памяти": {srvinfo.Report{OS: "Debian", Cores: 2, Disks: []srvinfo.Disk{{Mount: "/", Pct: 10}}}, "в проверенном замечаний нет   - не проверено %d"},
	} {
		d := stateData(serverState{Target: "web", Report: c.r}, time.Now())
		n := 0
		for _, r := range d.Rows {
			if strings.HasPrefix(r.Group, "НЕ ПРОВЕРЕНО") {
				n++
			}
		}
		want := c.want
		if strings.Contains(want, "%d") {
			want = fmt.Sprintf(want, n)
		}
		if got := ui.StripANSI(d.Head[0]); !strings.Contains(got, want) {
			t.Errorf("%s: %q, нужно %q", name, got, want)
		}
	}
}
