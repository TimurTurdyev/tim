package servers

import (
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/par"
)

// State: сервер сводки для окна.
type State = serverState

// Summary: худший уровень и он же словами.
func (s serverState) Summary() (level.Level, string) { return s.level(), s.state() }

// Asked: когда спросили.
func (s serverState) Asked() time.Time { return s.asked }

// Same: оба имени - один и тот же вход.
func Same(a, b string) bool { return a == b || LoginOf(a) == LoginOf(b) }

// Last: последнее известное состояние и когда его сняли - без захода на сервер.
func Last(s Server) (State, time.Time, bool) { return saved(s.Alias) }

// News: что на сервере нового с прошлого раза и еще не отмечено своим.
func News(alias string) []string { return pendingWords(alias) }

// Each опрашивает серверы и отдает каждый по готовности: медленный не держит остальных. fn зовется
// из разных горутин.
func Each(targets []Server, fn func(State)) {
	par.Map(targets, serversLimit, func(s Server) struct{} {
		// Пока очередь дошла, вход могли отключить.
		if !Off(s.Alias) {
			fn(collect(s))
		}
		return struct{}{}
	})
}
