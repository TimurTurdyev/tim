package servers

import (
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/baseline"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sshconf"
	"github.com/TimurTurdyev/tim/internal/sshx"
)

// Списки серверов ssh не запускают: ssh -G выполняет Match exec из конфига. Куда ведет имя, видно из самого конфига
// или запомнено с последнего опроса.

// answers: что ssh ответил про имена при этом содержимом конфига.
type answers struct {
	Config string                 `json:"config"`
	Where  map[string]sshx.Target `json:"where"`
}

// Listed: сервер списка. Login пуст - чей это вход, без ssh не узнать.
type Listed struct {
	Server
	Login string
	key   string
	near  string // адрес из конфига, которому без ssh верить нельзя
}

func answersPath() string { return paths.State("ssh-where", "where.json") }

func remembered() map[string]sshx.Target {
	e, ok := cache.Load[answers](answersPath())
	if !ok || e.Value.Config != sshconf.Mark() {
		return nil
	}
	return e.Value.Where
}

// resolve спрашивает ssh, куда ведет имя, и запоминает ответ для списков.
func resolve(alias string) sshx.Target {
	mark := sshconf.Mark()
	t := sshx.Resolve(alias)
	if t.Host == "" || mark == "" || runner.DryRun || !sshx.IsAlias(alias) {
		return t
	}
	defer cache.Lock(paths.State("ssh-where"))()
	where := remembered()
	if where[alias] == t || mark != sshconf.Mark() {
		return t
	}
	if where == nil {
		where = map[string]sshx.Target{}
	}
	where[alias] = t
	_ = cache.Store(answersPath(), answers{mark, where}, 0o600)
	return t
}

// List: что опрашивается без явных имен, по одному входу на машину, - без запуска ssh.
func List() []Listed {
	logins, err := Logins()
	if err != nil {
		return nil
	}
	where := remembered()
	var all []Listed
	var ways []way
	for _, l := range logins {
		if l.Off || l.Git {
			continue
		}
		one, w := Listed{Server: Server{Alias: l.Alias}, near: l.Address()}, way{l.Alias, l.Address(), l.User == "root"}
		t, ok := where[l.Alias]
		if !ok && !l.Unsure && l.User != "" && l.Address() != "" {
			t, ok = sshx.Target{Host: l.Host, User: l.User, Port: l.Port}, true
			if !strings.Contains(t.Host, ":") {
				t.Host = strings.ToLower(t.Host) // так же поступает ssh, кроме адресов IPv6
			}
		}
		if ok {
			one.Login, one.key = loginAt(t), keyAt(t)
			w.machine, w.root = strings.ToLower(t.Host)+":"+t.Port, t.User == "root"
		}
		all, ways = append(all, one), append(ways, w)
	}
	out := make([]Listed, 0, len(all))
	for _, i := range onePer(ways) {
		out = append(out, all[i])
	}
	return out
}

func loginAt(t sshx.Target) string { return t.User + "@" + t.Host + ":" + t.Port }

func keyAt(t sshx.Target) string { return t.Host + "-" + t.Port }

// Last: последнее известное состояние под этим входом и когда его сняли.
func (l Listed) Last() (State, time.Time, bool) {
	if l.Login == "" {
		return State{}, time.Time{}, false
	}
	return recall[serverState]("servers", l.Login)
}

// News: что на сервере нового и еще не отмечено своим.
func (l Listed) News() []string {
	if l.key == "" {
		return nil
	}
	return newsWords(unexplainedOn(l.key))
}

// unexplainedOn: новое на машине, которое обход не объяснил.
func unexplainedOn(key string) []baseline.Item {
	var out []baseline.Item
	for _, it := range baseline.Pending("server-" + key) {
		if explainedOn(key, it) == "" {
			out = append(out, it)
		}
	}
	return out
}
