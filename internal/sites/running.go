package sites

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const dryChecks = "--dry-run: проверки не было, в сеть tim не ходил"

// live: проверки, которые идут в этом tim. Экран можно закрыть и открыть заново, а проверка останется одной.
var live = &runners{list: map[string]*running{}}

// running: одна идущая проверка сайта. since - когда прочитан список, из которого он взят.
type running struct {
	kind  string // history.Check или history.Steps
	since time.Time
	steps []reach.Step
	stop  context.CancelFunc
	owner any  // экран, с которым проверка уходит
	saved bool // ответ уже пишется, останавливать поздно
}

// runners: на один сайт одновременно идет что-то одно.
type runners struct {
	mu   sync.Mutex
	list map[string]*running
	rev  int
}

func (l *runners) begin(host string, r *running) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.now(host) != nil {
		return false
	}
	l.drop(host)
	l.list[host] = r
	l.rev++
	return true
}

// now: идущая проверка. Ответ про убранный сайт уже никому не нужен, даже если его добавили снова.
func (l *runners) now(host string) *running {
	r := l.list[host]
	if r == nil || history.Removed(host, r.since) {
		return nil
	}
	return r
}

func (l *runners) drop(host string) {
	if r := l.list[host]; r != nil {
		if r.stop != nil {
			r.stop()
		}
		delete(l.list, host)
		l.rev++
	}
}

// end: проверка кончилась. Если ее место уже заняла другая, та остается.
func (l *runners) end(host string, r *running) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.list[host] == r {
		delete(l.list, host)
	}
	l.rev++
}

// of: снимок идущей проверки, nil - ничего не идет.
func (l *runners) of(host string) *running {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.now(host)
	if r == nil {
		return nil
	}
	out := *r
	out.steps = slices.Clone(r.steps)
	return &out
}

// stopSteps: проверка по шагам останавливается сразу, прежний итог возвращается.
func (l *runners) stopSteps(host string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.list[host]; r == nil || r.kind != history.Steps || r.saved {
		return false
	}
	l.drop(host)
	return true
}

// leave: экран закрыт, его проверки по шагам смотреть некому.
func (l *runners) leave(owner any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for host, r := range l.list {
		if r.kind == history.Steps && r.owner == owner && !r.saved {
			l.drop(host)
		}
	}
}

// commit: последнее слово перед записью. Остановка и запись решаются под одним замком, поэтому бывает только что-то одно.
func (l *runners) commit(host string, r *running) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.now(host) != r {
		return false
	}
	r.saved = true
	l.rev++
	return true
}

func (l *runners) mark() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return fmt.Sprint(l.rev)
}

// freshList: список сайтов вместе с временем, когда его начали читать.
func freshList() (*config.Config, time.Time, error) {
	since := time.Now()
	cfg, err := config.Load()
	if err != nil {
		return nil, since, fmt.Errorf("проверка не начата, список сайтов не прочитан: %w", err)
	}
	return cfg, since, nil
}

// check проверяет один сайт, а с пустым only - все. Каждый показывается по готовности, занятые не спрашиваются второй раз.
func (l *runners) check(only string) (string, error) {
	cfg, since, err := freshList()
	if err != nil {
		return "", err
	}
	hosts := Hosts(cfg)
	switch {
	case only != "" && !slices.Contains(hosts, only):
		return "", fmt.Errorf("%s в списке уже нет", only)
	case runner.DryRun:
		return dryChecks, nil
	case only != "":
		hosts = []string{only}
	case len(hosts) == 0:
		return "", errors.New("проверять нечего: сайтов в списке нет")
	}
	mine := map[string]*running{}
	for _, h := range hosts {
		if r := (&running{kind: history.Check, since: since}); l.begin(h, r) {
			mine[h] = r
		}
	}
	busy := len(hosts) - len(mine)
	hosts = slices.DeleteFunc(hosts, func(h string) bool { return mine[h] == nil })
	if len(hosts) == 0 {
		return "уже проверяется, дождись ответа", nil
	}
	var shared DomainChecks
	losses := par.Map(hosts, par.Limit, func(h string) error {
		defer l.end(h, mine[h])
		if history.Removed(h, since) {
			return nil
		}
		return keepRow(SiteRow(h, &shared), history.CLI, since)
	})
	hosts = slices.DeleteFunc(hosts, func(h string) bool { return history.Removed(h, since) })
	if err := unsaved(losses); err != nil {
		return "", err
	}
	return checkedText(hosts, busy), nil
}

func checkedText(hosts []string, busy int) string {
	ill := 0
	for _, h := range hosts {
		if s := stateOf(h); s.group == siteBad || s.group == siteWarn {
			ill++
		}
	}
	text := "проверено: " + ui.Count(len(hosts), "сайт", "сайта", "сайтов")
	if len(hosts) == 1 {
		s := stateOf(hosts[0])
		_, said := s.headline()
		text = hosts[0] + ": " + said
		if n := len(s.causes()); n > 0 {
			text += ", " + ui.Count(n, "замечание", "замечания", "замечаний")
		}
	} else if ill > 0 {
		text += ", " + fmt.Sprint(ill) + " с бедой"
	}
	if busy > 0 {
		text += ", " + ui.Count(busy, "сайт уже проверялся", "сайта уже проверялись", "сайтов уже проверялись")
	}
	return text
}

// unsaved: ответы получены, но записаны не все. Прежняя карточка не должна сойти за новую.
func unsaved(losses []error) error {
	var card, log error
	for _, err := range losses {
		if e, ok := errors.AsType[lostError](err); ok {
			card, log = errors.Join(card, e.card), errors.Join(log, e.log)
		}
	}
	first := func(err error) string {
		line, _, _ := strings.Cut(err.Error(), "\n")
		return line
	}
	switch {
	case card != nil && log != nil:
		return errors.New("ответ получен, но не записан ни в карточку, ни в историю, на экране прежний: " + first(card))
	case card != nil:
		return errors.New("ответ получен, но карточка не обновлена, в ней прежний: " + first(card))
	case log != nil:
		return errors.New("карточка обновлена, но в историю ответ не записан: " + first(log))
	}
	return nil
}

// walk занимает сайт сразу, еще до чтения списка: уход с экрана или остановка застанут проверку, даже если она не успела
// начаться. Остановленная ничего не говорит: об этом скажет тот, кто остановил.
func (l *runners) walk(host string, owner any) func() (string, error) {
	ctx, stop := context.WithCancel(context.Background())
	mine := &running{kind: history.Steps, since: time.Now(), steps: reach.Blank(), stop: stop, owner: owner}
	if !l.begin(host, mine) {
		stop()
		return func() (string, error) {
			return host + " уже проверяется, дождись ответа", nil
		}
	}
	return func() (string, error) {
		defer stop()
		defer l.end(host, mine)
		return l.steps(ctx, host, mine)
	}
}

func (l *runners) steps(ctx context.Context, host string, mine *running) (string, error) {
	cfg, _, err := freshList()
	switch {
	case ctx.Err() != nil:
		return "", nil
	case err != nil:
		return "", err
	case !slices.Contains(Hosts(cfg), host):
		return "", fmt.Errorf("%s в списке уже нет", host)
	case runner.DryRun:
		return dryChecks, nil
	}
	r, err := stepsUntil(ctx, cfg, mine.since, host, history.CLI, func(s reach.Step) {
		l.mu.Lock()
		defer l.mu.Unlock()
		if i := slices.IndexFunc(mine.steps, func(o reach.Step) bool { return o.ID == s.ID }); i >= 0 {
			mine.steps[i] = s
		}
		l.rev++
	}, func() bool { return l.commit(host, mine) })
	switch {
	case ctx.Err() != nil:
		return "", nil
	case err != nil:
		return "", unsaved([]error{err})
	}
	return host + ": " + r.Text, nil
}
