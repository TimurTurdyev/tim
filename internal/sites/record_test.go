package sites

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

func row(asked time.Time, l level.Level, text string) health.Row {
	return health.Row{Name: "shop.invalid", Checks: []health.Check{{Name: "сайт", Level: l, Text: text, At: asked}}}
}

// Ответ на вопрос, заданный раньше, не заменяет карточку, а в журнал попадает на свое место. После удаления сайта его
// ответы не нужны никому.
func TestLateRow(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	now := time.Now().Add(-time.Hour)
	for _, r := range []health.Row{row(now, level.OK, "200"), row(now.Add(-time.Minute), level.Bad, "503"), row(now.Add(time.Second), level.Skip, "-")} {
		if err := keepRow(r, history.App, r.Checks[0].At); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := health.SavedRow("shop.invalid"); s.Get("сайт").Text != "200" {
		t.Errorf("в карточке %+v", s.Get("сайт"))
	}
	if s, at, _ := Last("shop.invalid"); !at.Equal(now) || !s.Get("сайт").At.IsZero() {
		t.Errorf("прежний ответ показан как свежий: %v, жду %v", at, now)
	}
	list, err := history.List("shop.invalid")
	if err != nil || len(list) != 3 || list[0].Items[0].Text != "-" || list[2].Items[0].Text != "503" {
		t.Fatalf("%+v %v", list, err)
	}
	if err := Forget("shop.invalid"); err != nil {
		t.Fatal(err)
	}
	if err := keepRow(row(time.Now(), level.Bad, "500"), history.App, now); err != nil {
		t.Fatal(err)
	}
	if s, _ := health.SavedRow("shop.invalid"); s.Get("сайт").Text != "200" {
		t.Error("ответ прежней записи попал в карточку новой")
	}
	if list, _ := history.List("shop.invalid"); len(list) != 3 {
		t.Error("ответ прежней записи попал в журнал")
	}
}

// Проверка по шагам не трогает общую, помнит прошлые удачные ответы и не пишет в журнал путь и параметры.
func TestStepsApart(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	site := fakenet.Site{Addrs: []string{"192.0.2.17"}, Status: 302, Location: "https://login.shop.invalid/in?token=secret"}
	n, err := fakenet.New(func() map[string]fakenet.Site { return map[string]fakenet.Site{"shop.invalid": site} }, nil)
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	was := time.Now().Add(-3 * time.Hour)
	_ = keepRow(row(was, level.OK, "200"), history.App, was)
	before, _ := health.SavedRow("shop.invalid")
	cfg := &config.Config{Sites: []string{"shop.invalid"}, Hosts: []config.Host{{Addr: "192.0.2.0/24"}}}
	if _, err := Steps(context.Background(), cfg, time.Now(), "shop.invalid", history.App, nil); err != nil {
		t.Fatal(err)
	}
	site.TCP = fakenet.Refused
	if _, err := Steps(context.Background(), cfg, time.Now(), "shop.invalid", history.App, nil); err != nil {
		t.Fatal(err)
	}
	last, good := LastSteps("shop.invalid")
	if last.Stop != reach.TCP || !strings.HasPrefix(good[reach.HTTP].Text, "302") || good[reach.Route].Rule != "Обход VPN настроен: 192.0.2.0/24" {
		t.Errorf("%+v %+v", last, good)
	}
	if after, _ := health.SavedRow("shop.invalid"); !after.At.Equal(before.At) || after.Get("сайт").Text != "200" {
		t.Error("проверка по шагам задела общую")
	}
	list, _ := history.List("shop.invalid")
	if text, _ := json.Marshal(list); len(list) != 3 || strings.Contains(string(text), "token") || strings.Contains(string(text), "/in") {
		t.Errorf("%s", text)
	}
	if _, err := Steps(context.Background(), &config.Config{Sites: []string{}}, time.Now(), "shop.invalid", history.CLI, nil); err != nil {
		t.Fatal(err)
	}
	if list, _ := history.List("shop.invalid"); len(list) != 3 {
		t.Error("чужой сайт попал в журнал")
	}
}

// Сайт убрали и вернули, пока он ждал очереди или пока итог по шагам шел к записи: ни запроса, ни следа.
func TestRemovedInQueue(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	asked := false
	n, err := fakenet.New(func() map[string]fakenet.Site { asked = true; return nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	since := time.Now()
	if err := Forget("shop.invalid"); err != nil {
		t.Fatal(err)
	}
	Each([]string{"shop.invalid"}, since, history.App, func(string, error) {})
	r := &reach.Result{Host: "shop.invalid", Started: time.Now(), Ended: time.Now(), Steps: reach.Blank()}
	if err := saveSteps(r, history.App, since, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	last, _ := LastSteps("shop.invalid")
	list, _ := history.List("shop.invalid")
	if asked || last != nil || len(list) != 0 {
		t.Errorf("запрос %v, шаги %v, журнал %v", asked, last, list)
	}
}

// Запись прежней версии показывается с точными текстами, а сама не меняется.
func TestOldRule(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	const old = "Обход VPN не настроен, сети as: не сверялись"
	path := cache.Path(stepsDir(), "shop.invalid")
	r := &reach.Result{Host: "shop.invalid", Steps: []reach.Step{{ID: reach.Route, State: reach.Done, Rule: old}, {ID: reach.TCP, State: reach.Done, Note: "Ответил 192.0.2.17"}}}
	if err := cache.Store(path, stepsSaved{Last: r}, 0o600); err != nil {
		t.Fatal(err)
	}
	if last, _ := LastSteps("shop.invalid"); last.Step(reach.Route).Rule != netsUnread {
		t.Errorf("показано %q", last.Step(reach.Route).Rule)
	}
	if last, _ := LastSteps("shop.invalid"); last.Step(reach.TCP).Note != "Адрес соединения: 192.0.2.17" {
		t.Errorf("показано %q", last.Step(reach.TCP).Note)
	}
	if e, _ := cache.Load[stepsSaved](path); e.Value.Last.Step(reach.Route).Rule != old {
		t.Error("запись переписана")
	}
}

func TestBypassRule(t *testing.T) {
	peer := netip.MustParseAddr("192.0.2.17")
	for addr, want := range map[string]string{"shop.invalid": "настроен: shop", "192.0.2.17": "настроен: 192", "192.0.2.0/24": "настроен: 192.0.2.0/24",
		"other.invalid": "не настроен", "as:64500": "Среди имен и адресов обхода VPN нет, сети as: не сверялись"} {
		if got := bypassRule([]config.Host{{Addr: addr}}, "shop.invalid", peer); !strings.Contains(got, want) {
			t.Errorf("%s: %s", addr, got)
		}
	}
}
