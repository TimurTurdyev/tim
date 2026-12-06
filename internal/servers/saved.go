package servers

import (
	"errors"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sshx"
)

// Кэш состояния серверов: список Серверов и ВНИМАНИЕ на главном открываются из него, не заходя
// по ssh на каждый алиас; ssh - по enter или r. Ответ принадлежит входу - пользователю, адресу и порту: у другого
// пользователя на той же машине видно другое.

var errMoved = errors.New("вход изменился в ~/.ssh/config, пока сервер отвечал: повтори")

// kept: значение и вход, которому оно принадлежит.
type kept[T any] struct {
	Login string `json:"login"`
	Value T      `json:"value"`
}

// LoginOf: чей ответ придет под этим именем.
func LoginOf(alias string) string {
	t := sshx.Resolve(alias)
	if t.Host == "" {
		return alias
	}
	return t.User + "@" + t.Host + ":" + t.Port
}

func keep[T any](dir, login string, v T, at time.Time) {
	if !runner.DryRun {
		_ = cache.StoreAt(cache.Path(paths.State(dir), login), kept[T]{login, v}, 0o644, at)
	}
}

func recall[T any](dir, login string) (T, time.Time, bool) {
	e, ok := cache.Load[kept[T]](cache.Path(paths.State(dir), login))
	if !ok || e.Value.Login != login {
		var none T
		return none, time.Time{}, false
	}
	return e.Value.Value, e.Fetched, true
}

// save запоминает состояние доступного сервера со временем вопроса; недоступный не затирает последнее известное,
// а опоздавший ответ - более новый.
func save(s serverState) {
	if runner.DryRun || s.Err != "" {
		return
	}
	defer cache.Lock(paths.State("servers"))()
	if _, at, ok := recall[serverState]("servers", s.Login); ok && at.After(s.asked) {
		return
	}
	keep("servers", s.Login, s, s.asked)
}

// saved: последнее известное состояние сервера под этим входом и когда его сняли.
func saved(target string) (serverState, time.Time, bool) {
	return recall[serverState]("servers", LoginOf(target))
}

// collect: состояние сервера по ssh, удачное - в кэш.
func collect(t Server) serverState {
	s, err := ask(t.Alias)
	if err != nil {
		s.Err = sshError(err)
	}
	return s
}

// ask спрашивает сервер. Вход сверяется и после ответа: запись могли поправить, пока сервер думал.
func ask(alias string) (serverState, error) {
	s := serverState{Target: alias, Login: LoginOf(alias), asked: time.Now()}
	r, err := collectFull(alias)
	if err == nil && LoginOf(alias) != s.Login {
		err = errMoved
	}
	if err != nil {
		return s, err
	}
	s.Report, s.Findings = r, evaluate(alias, r)
	s.Remembered = observe(alias, r)
	save(s)
	return s, nil
}
