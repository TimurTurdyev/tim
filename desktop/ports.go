package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/paths"
)

// Группы списка портов по порядку на экране.
const (
	portForgotten = iota
	portProject
	portContainer
	portSystem
)

// innerDirs: папки внутри проекта, по имени которых проект не узнать.
var innerDirs = []string{"app", "public", "src", "web", "frontend", "backend"}

// port: строка списка портов и ее карточка.
type port struct {
	ID         string `json:"id"`
	Ports      []int  `json:"ports"`
	Project    string `json:"project"`
	Kind       string `json:"kind"`
	Group      int    `json:"group"`
	Why        string `json:"why,omitempty"` // почему похоже на забытый
	Agent      string `json:"agent,omitempty"`
	AgentTitle string `json:"agentTitle,omitempty"`
	Network    bool   `json:"network"` // виден из локальной сети
	Uptime     int64  `json:"uptime"`  // секунды
	Memory     int64  `json:"memory"`
	PID        string `json:"pid"`
	Command    string `json:"command"`
	Dir        string `json:"dir,omitempty"`
	Container  string `json:"container,omitempty"`
	Image      string `json:"image,omitempty"`
	Neighbour  string `json:"neighbour,omitempty"` // чужая программа на том же порту
	Engine     bool   `json:"engine"`              // сам Docker или OrbStack: останавливать нельзя

	row machine.PortRow
}

func portOf(r machine.PortRow) port {
	p := port{ID: r.Listener.PID + "-" + r.Port, Kind: r.Kind, Why: r.Why(), Uptime: int64(r.Uptime.Seconds()),
		Memory: r.RSS, PID: r.Listener.PID, Command: cmp.Or(r.Args, r.Proc.Command), Dir: r.Dir, Engine: r.Engine(),
		Network: r.Network && r.Dir != "", row: r}
	for _, s := range r.Ports {
		if n, err := strconv.Atoi(s); err == nil {
			p.Ports = append(p.Ports, n)
		}
	}
	if r.Agent != nil {
		p.Agent, p.AgentTitle = r.Agent.Name, r.Agent.Title
	}
	var names []string
	for _, n := range r.Neighbours() {
		names = append(names, fmt.Sprintf("%s (pid %s)", filepath.Base(cmp.Or(n.Command, "чужой процесс")), n.PID))
	}
	p.Neighbour = strings.Join(names, ", ")
	if r.Container != nil {
		p.Container, p.Image = r.Container.Name, r.Container.Image
	}
	project := projectOf(cmp.Or(r.Dir, r.Cwd))
	p.Project = cmp.Or(p.Container, project, p.Kind, "неизвестно")
	switch {
	case p.Why != "":
		p.Group = portForgotten
	case p.Container != "" || p.Engine:
		p.Group = portContainer
		if p.Engine {
			p.Project = cmp.Or(p.Kind, "Docker")
		}
	case project != "" || p.Agent != "":
		p.Group = portProject
	default:
		p.Group = portSystem
	}
	return p
}

// projectOf: имя проекта по папке. Скрытая папка и все под ней - кухня проекта, а не проект; app и public
// ничего не говорят, имя стоит выше.
func projectOf(dir string) string {
	rel, err := filepath.Rel(paths.Home(), dir)
	if dir == "" || err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if i := slices.IndexFunc(parts, func(s string) bool { return strings.HasPrefix(s, ".") }); i >= 0 {
		parts = parts[:i]
	}
	for len(parts) > 1 && slices.Contains(innerDirs, parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	if len(parts) == 0 || parts[0] == "Library" {
		return ""
	}
	return parts[len(parts)-1]
}

func (a *desk) loadPorts() {
	if !a.portsBusy.CompareAndSwap(false, true) {
		return
	}
	defer a.portsBusy.Store(false)
	rows := machine.PortsFull(a.env.Cfg)
	list := make([]port, 0, len(rows))
	for _, r := range rows {
		list = append(list, portOf(r))
	}
	a.change(func(v *view) {
		// Совсем без портов машина не бывает: это не ответил lsof, прошлый список полезнее пустого.
		if len(list) == 0 && len(v.Ports) > 0 {
			v.PortsError = "список портов не пришел"
			return
		}
		v.Ports, v.PortsAt, v.PortsError = list, now(), ""
	})
}

func (a *desk) stopPort(id string) {
	p, ok := a.port(id)
	if !ok {
		a.say("Этого процесса уже нет в списке")
		return
	}
	a.say(fmt.Sprintf("Останавливаю %s, порт %d...", p.Project, p.Ports[0]))
	if _, err := machine.Stop(p.row); err != nil {
		a.say("Не остановлено: " + err.Error())
	} else {
		a.say(fmt.Sprintf("Остановлено: %s, порт %d", p.Project, p.Ports[0]))
	}
	a.loadPorts()
}

func (a *desk) port(id string) (port, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := slices.IndexFunc(a.view.Ports, func(p port) bool { return p.ID == id })
	if i < 0 {
		return port{}, false
	}
	return a.view.Ports[i], true
}
