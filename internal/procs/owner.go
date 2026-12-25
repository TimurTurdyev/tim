package procs

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/runner"
)

const codexProgram = "codex"

// quietPrograms: агенты, которых не узнать по меткам запущенного ими: без дела они ничего и не запускают.
var quietPrograms = []string{codexProgram, "opencode"}

var envLine = regexp.MustCompile(`(?m)^\s*(\d+)\s(.*)$`)

// Claim: чей процесс для сессии, из которой позвали tim.
type Claim int

const (
	Unknown Claim = iota // меток агента не видно: запустил человек, служба или macOS скрыла окружение
	Mine
	Closed // подняла сессия, которой больше нет
	Theirs // подняла другая сессия, и она работает
	Shared // внутри работает другой агент: терминал, tmux
	Self   // предок самого tim: без него агент погас бы сам
)

// marks: следы агентов у процесса.
type marks struct {
	sessions []string // ближняя первой: у агента, которого позвал другой, метки обоих
	pid      string   // процесс агента; у codex он один на все сессии, поэтому пусто
	line     []string // предки
	agent    Agent
	closed   bool
}

// Caller: сессия агента, из которой запущен сам tim.
type Caller struct {
	own  marks
	look *lineage
}

// Asked: кто позвал tim; nil - человек или метки не видны.
func Asked() *Caller {
	look := newLineage()
	me := marksIn(strings.Join(os.Environ(), "\n"))
	pid := strconv.Itoa(os.Getpid())
	look.env[pid] = me
	own := look.read(pid)
	if len(own.sessions) == 0 && own.pid == "" {
		return nil
	}
	return &Caller{own: own, look: look}
}

// Claims: чей каждый из pids и какой агент его поднял.
func (c *Caller) Claims(pids []string) (map[string]Claim, map[string]Agent) {
	claims, agents := map[string]Claim{}, map[string]Agent{}
	for _, pid := range pids {
		it := c.look.read(pid)
		claims[pid], agents[pid] = claim(c.own, it, pid), it.agent
		if claims[pid] == Unknown && c.look.shelters(pid) {
			claims[pid] = Shared
		}
	}
	return claims, agents
}

// claim: чужим называется только явно чужое. Номер сессии после /clear другой, а процесс агента тот же. Вложенный
// агент своего хозяина не гасит, хозяин его - может.
func claim(me, it marks, pid string) Claim {
	marked := len(it.sessions) > 0
	switch {
	case slices.Contains(me.line, pid):
		return Self
	case marked && len(me.sessions) > 0 && slices.Contains(it.sessions, me.sessions[0]),
		me.pid != "" && (it.pid == me.pid || slices.Contains(it.line, me.pid)):
		return Mine
	case !marked && (it.pid == "" || slices.Contains(me.line, it.pid)): // общий предок-агент ничего не говорит о сессии
		return Unknown
	case it.closed:
		return Closed
	}
	return Theirs
}

// lineage: все процессы одним снимком - кто чей родитель и какие на ком метки.
type lineage struct {
	parent map[string]string
	name   map[string]string
	age    map[string]time.Duration
	env    map[string]map[string]string // нет записи - система скрыла окружение
	agents map[string]bool              // сами программы агентов
}

func newLineage() *lineage {
	var out string
	l := &lineage{parent: map[string]string{}, name: map[string]string{}, age: map[string]time.Duration{}}
	par.All(
		func() { out, _ = runner.Output("ps", "-Ao", "pid=,ppid=,rss=,etime=,comm=") },
		func() { l.env = environs() },
	)
	for pid, p := range ParsePs(out) {
		l.parent[pid], l.name[pid], l.age[pid] = p.PPID, filepath.Base(p.Command), p.Uptime
	}
	l.agents = l.programs()
	return l
}

// environs: метки каждого процесса, чье окружение видно.
func environs() map[string]map[string]string {
	out := map[string]map[string]string{}
	if runtime.GOOS == "linux" {
		files, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, f := range files {
			if data, _ := os.ReadFile(f); len(data) > 0 {
				out[filepath.Base(filepath.Dir(f))] = marksIn(strings.ReplaceAll(string(data), "\x00", "\n"))
			}
		}
		return out
	}
	text, _ := runner.Output("ps", "-E", "-ww", "-Ao", "pid=,command=")
	for _, m := range envLine.FindAllStringSubmatch(text, -1) {
		if strings.Contains(m[2], " PATH=") {
			out[m[1]] = marksIn(m[2])
		}
	}
	return out
}

// programs: метки агент ставит тому, что запускает, а на нем самом их нет. По этому он и узнается.
func (l *lineage) programs() map[string]bool {
	out := map[string]bool{}
	for pid, name := range l.name {
		out[pid] = slices.Contains(quietPrograms, name)
	}
	for pid, env := range l.env {
		if !marked(env) {
			continue
		}
		up := l.parent[pid]
		if above, seen := l.env[up]; seen && up != "1" && !marked(above) {
			out[up] = true
		}
	}
	return out
}

// read собирает следы: метки самого процесса, а без них - ближайшего предка, у которого они есть.
func (l *lineage) read(pid string) marks {
	m := marks{line: l.up(pid)}
	for _, at := range append([]string{pid}, m.line...) {
		env := l.env[at]
		if a, ok := agentOf(env); ok {
			m.agent = a
			if codex := codexSession(env); codex != "" {
				m.sessions = append(m.sessions, codex)
			} else {
				m.pid = env["CLAUDE_PID"]
			}
			if id := env["CLAUDE_CODE_SESSION_ID"]; id != "" {
				m.sessions = append(m.sessions, id)
			}
			m.closed = l.gone(pid, m)
			return m
		}
		if l.agents[at] {
			m.agent, m.pid = Agent{Name: l.name[at], Alive: true}, at
			return m
		}
	}
	return m
}

// up: предки процесса снизу вверх, без init.
func (l *lineage) up(pid string) []string {
	var line []string
	for at := l.parent[pid]; at != "" && at != "0" && at != "1" && !slices.Contains(line, at); at = l.parent[at] {
		line = append(line, at)
	}
	return line
}

// shelters: среди потомков процесса есть агент.
func (l *lineage) shelters(pid string) bool {
	for agent, yes := range l.agents {
		if yes && slices.Contains(l.up(agent), pid) {
			return true
		}
	}
	return false
}

// gone: сессия закрыта. Номер процесса агента мог достаться другому: агент всегда старше того, что запустил. Codex
// своего номера не дает, поэтому закрыта она наверняка, только если старше процесса нет ни одного codex: молчать
// работающая сессия может и сутки.
func (l *lineage) gone(pid string, m marks) bool {
	if m.pid != "" {
		return l.parent[m.pid] == "" || l.age[m.pid] < l.age[pid]
	}
	for at, name := range l.name {
		if name == codexProgram && l.age[at] >= l.age[pid] {
			return false
		}
	}
	return true
}
