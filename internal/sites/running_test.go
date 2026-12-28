package sites

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

const shop = "shop.invalid"

// oneShop: список из одного сайта, его сеть и свой реестр проверок. asked - сколько раз спросили DNS.
func oneShop(t *testing.T) (l *runners, asked func() int) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TIM_STATE_DIR", dir)
	t.Setenv("TIM_CONFIG", filepath.Join(dir, "config.toml"))
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`sites = ["shop.invalid"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := make(chan struct{}, 100)
	n, err := fakenet.New(func() map[string]fakenet.Site {
		return map[string]fakenet.Site{shop: {Addrs: []string{"192.0.2.17"}, Status: 200, Days: 90}}
	}, func(_ context.Context, _, stage string) error {
		if stage == "dns" {
			calls <- struct{}{}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	return &runners{list: map[string]*running{}}, func() int { return len(calls) }
}

func traces(t *testing.T) (*reach.Result, int) {
	t.Helper()
	last, _ := LastSteps(shop)
	list, err := history.List(shop)
	if err != nil {
		t.Fatal(err)
	}
	return last, len(list)
}

// Экран закрыли раньше, чем проверка успела начаться: в сеть она уже не идет.
func TestLeaveBeforeStart(t *testing.T) {
	l, asked := oneShop(t)
	screen := new(int)
	start := l.walk(shop, screen)
	if again, _ := l.walk(shop, screen)(); !strings.Contains(again, "уже проверяется") {
		t.Errorf("вторая проверка: %q", again)
	}
	l.leave(screen)
	text, err := start()
	last, events := traces(t)
	if text != "" || err != nil || asked() != 0 || last != nil || events != 0 || l.of(shop) != nil {
		t.Errorf("%q, %v, запросов %d, шаги %v, журнал %d", text, err, asked(), last, events)
	}
}

// Все ответы пришли, но запись ждет чужого замка: остановка еще успевает, и потом ничего не появляется.
func TestStopAtLock(t *testing.T) {
	for _, how := range []string{"остановка", "уход"} {
		l, _ := oneShop(t)
		unlock, err := cache.Hold(stepsDir())
		if err != nil {
			t.Fatal(err)
		}
		screen, done := new(int), make(chan string)
		start := l.walk(shop, screen)
		go func() {
			text, err := start()
			if err != nil {
				text = err.Error()
			}
			done <- text
		}()
		answered := func() bool { r := l.of(shop); return r != nil && r.steps[len(r.steps)-1].State == reach.Done }
		for end := time.Now().Add(5 * time.Second); !answered(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("ответов нет")
			}
		}
		time.Sleep(50 * time.Millisecond)
		if how == "уход" {
			l.leave(screen)
		} else if !l.stopSteps(shop) {
			t.Error("не остановилась")
		}
		unlock()
		text := <-done
		if last, events := traces(t); text != "" || last != nil || events != 0 {
			t.Errorf("%s: %q, шаги %v, журнал %d", how, text, last, events)
		}
	}
}

// Запись началась первой: остановить нельзя, и об остановке никто не говорит.
func TestStopAfterCommit(t *testing.T) {
	l, _ := oneShop(t)
	screen := new(int)
	start := l.walk(shop, screen)
	l.commit(shop, l.list[shop])
	l.leave(screen)
	if l.stopSteps(shop) || l.of(shop) == nil {
		t.Error("остановлена после начала записи")
	}
	if _, err := start(); err != nil {
		t.Fatal(err)
	}
	if last, events := traces(t); last == nil || events != 1 || l.of(shop) != nil {
		t.Errorf("шаги %v, журнал %d", last, events)
	}
}

// Замок не взять: ответа нет ни в карточке, ни в истории, и сказано про оба места.
func TestStepsNotSaved(t *testing.T) {
	l, _ := oneShop(t)
	if err := os.WriteFile(stepsDir(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := l.walk(shop, nil)()
	_, events := traces(t)
	if err == nil || !strings.Contains(err.Error(), "ни в карточку, ни в историю") || events != 0 {
		t.Errorf("%v, журнал %d", err, events)
	}
}

// Сайт убрали и вернули: старая проверка его больше не занимает и ничего не записывает.
func TestReturnedSite(t *testing.T) {
	l, _ := oneShop(t)
	old := l.walk(shop, nil)
	if err := Forget(shop); err != nil {
		t.Fatal(err)
	}
	if l.of(shop) != nil {
		t.Error("сайт занят проверкой, которая уже никому не нужна")
	}
	fresh := l.walk(shop, nil)
	if text, err := old(); text != "" || err != nil {
		t.Errorf("старая: %q, %v", text, err)
	}
	if _, err := fresh(); err != nil {
		t.Fatal(err)
	}
	if last, events := traces(t); last == nil || events != 1 {
		t.Errorf("новая: шаги %v, журнал %d", last, events)
	}
}

// Доступность решает ответ на самый новый вопрос, а почта и срок домена о ней не говорят.
func TestJudge(t *testing.T) {
	now := time.Now()
	site := func(at time.Time, l level.Level, text string) []health.Check {
		return []health.Check{{Name: siteName, Level: l, Text: text, At: at}, {Name: certName, Level: level.OK, Text: "90 дн"}, {Name: mailName, Level: level.OK, Text: "ok"}}
	}
	steps := func(at time.Time, l level.Level, text string) *reach.Result {
		return &reach.Result{Started: at, Ended: at.Add(time.Second), Level: l, Text: text, Brief: text, Stop: map[bool]string{true: reach.TLS}[l == level.Bad]}
	}
	mail := site(now, level.OK, "200")
	mail[2] = health.Check{Name: mailName, Level: level.Bad, Text: "нет MX", Detail: "почта: нет MX"}
	for name, c := range map[string]struct {
		s       siteState
		watched *opened
		group   int
		want    string
	}{
		"свежий таймаут важнее старого 200": {s: siteState{at: now, row: health.Row{Checks: site(now.Add(-time.Hour), level.OK, "200")}, last: steps(now, level.Bad, "TLS молчит")}, group: siteBad, want: "не открывается: TLS молчит"},
		"беда почты - замечание":            {s: siteState{at: now, row: health.Row{Checks: mail}}, group: siteWarn, want: "отвечает: 200"},
		"ранний вопрос пришел позже":        {s: siteState{at: now, row: health.Row{Checks: site(now, level.OK, "200")}, last: &reach.Result{Started: now.Add(-time.Minute), Ended: now.Add(time.Minute), Level: level.Bad, Text: "молчит"}}, group: siteOK, want: "отвечает: 200"},
		"известна только почта":             {s: siteState{row: health.Row{Checks: mail[2:]}}, group: siteWarn, want: "еще не проверяли"},
		"наблюдение новее":                  {s: siteState{at: now, row: health.Row{Checks: site(now.Add(-time.Hour), level.OK, "200")}}, watched: &opened{level: level.Bad, text: "не отвечает", asked: now, kind: history.Watch}, group: siteBad, want: "последняя смена состояния: не отвечает"},
	} {
		c.s.judge(c.watched)
		if _, said := c.s.headline(); c.s.group != c.group || !strings.Contains(said, c.want) {
			t.Errorf("%s: группа %d, %q", name, c.s.group, said)
		}
	}
}

// Мониторинг и разовая проверка спрашивают по-разному: расхождение - только то, что видно в словах обоих.
func TestDiffers(t *testing.T) {
	now := time.Now()
	oneShop(t)
	for name, c := range map[string]struct {
		open opened
		site fakenet.Site
		want bool
	}{
		"то же":                       {opened{text: "200"}, fakenet.Site{}, false},
		"было 200, стало 404":         {opened{text: "200"}, fakenet.Site{Status: 404}, true},
		"было 404, стало 200":         {opened{level: level.Warn, text: "сайт отвечает 404", brief: "404"}, fakenet.Site{}, true},
		"общая прошла по редиректу":   {opened{text: "200"}, fakenet.Site{Status: 301, Location: "/a"}, false},
		"по шагам редиректа не было":  {opened{text: "200", kind: history.Steps}, fakenet.Site{Status: 301, Location: "/a"}, true},
		"порт закрыт, стал просрочен": {opened{level: level.Bad, text: "Сервер отказал в соединении", brief: "порт закрыт"}, fakenet.Site{TLS: "expired"}, true},
		"просрочен оба раза":          {opened{level: level.Bad, text: "Сертификат просрочен", brief: "сертификат"}, fakenet.Site{TLS: "expired"}, false},
		"ошибка 500, стал просрочен":  {opened{level: level.Bad, text: "смена: 500"}, fakenet.Site{TLS: "expired"}, true},
		"причина непонятна":           {opened{level: level.Bad, text: "нет ответа", why: "сайт не отвечает: EOF"}, fakenet.Site{TLS: "expired"}, false},
	} {
		c.site.Addrs = []string{"192.0.2.17"}
		n, err := fakenet.New(func() map[string]fakenet.Site { return map[string]fakenet.Site{shop: c.site} }, nil)
		if err != nil {
			t.Fatal(err)
		}
		webnet.Use(n)
		l, _ := oneoff.Run(t.Context(), shop, oneoff.Ask{}, func(oneoff.Look) {})
		c.open.level = max(c.open.level, level.OK)
		c.open.at = now.Add(-time.Hour)
		s := siteState{open: &c.open}
		if got := s.differs(&l); (got != "") != c.want {
			t.Errorf("%s: %q, разовая %q", name, got, l.Verdict.Key)
		}
	}
}
