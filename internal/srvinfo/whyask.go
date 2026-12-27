package srvinfo

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/shellq"
	"github.com/TimurTurdyev/tim/internal/sshx"
)

const (
	// WhyLimit: сколько ждать один заход "почему" вместе с соединением. Сам скрипт укладывается в 25 с.
	WhyLimit = 40 * time.Second
	whySince = 24 * time.Hour
	// whyLonger: на сколько дольше идет заход, если надо еще и смотреть, чем занят сервер.
	whyLonger = 15 * time.Second
	// whyReady: эту строку скрипт печатает, когда пора открывать страницу еще раз.
	whyReady = "@@ready"
)

//go:embed whyapache.sh
var whyApache string

//go:embed whyapachepage.sh
var whyApachePage string

//go:embed whycaddy.sh
var whyCaddy string

//go:embed whylost.sh
var whyLost string

//go:embed whyslow.sh
var whySlow string

//go:embed whywatch.sh
var whyWatch string

//go:embed why.sh
var whyMain string

// whyScript: сначала функции для отдельных веб-серверов, потом сам ход.
var whyScript = whyApache + whyApachePage + whyCaddy + whyLost + whySlow + whyMain

// WhyAsk: о чем спросить сервер. Page - страница, которую открывали; Status - чем она ответила, 0 - не ответила;
// Blocked - соединиться не вышло, BadCert - не принят сертификат. Addr - по какому адресу соединились: блок Apache зависит и от него.
// Mark - метка нашего запроса.
type WhyAsk struct {
	Site, Page, Addr string
	Mark             string
	Status           int
	Blocked, BadCert bool
	Past             bool // нужны все сбои за сутки, а не нынешний
	// Look: сколько смотреть, чем занят сервер, пока страницу открывают еще раз; 0 - не смотреть. Slow - с какого времени
	// ответ этой страницы считать медленным, 0 - не считать.
	Look, Slow time.Duration
	Ready      func() // сервер смотрит, пора открывать; ждать в ней нельзя
}

// WhyScript: скрипт под вопрос a.
func WhyScript(a WhyAsk) string {
	net := "0"
	switch {
	case a.Blocked:
		net = "1"
	case a.BadCert:
		net = "2"
	}
	past := ""
	if a.Past {
		past = "1"
	}
	watch := ""
	if a.Look > 0 {
		watch = "WATCH=" + shellq.Quote(whyWatch) + "\nLOOK=" + strconv.Itoa(int(a.Look.Seconds())) + "\nLIMIT=" + strconv.Itoa(int((25*time.Second + whyLonger).Seconds())) + "\n"
	}
	if a.Slow > 0 {
		watch += "SLOW=" + strconv.FormatFloat(a.Slow.Seconds(), 'f', 1, 64) + "\n"
	}
	return watch + "SITE=" + shellq.Quote(a.Site) + "\nADDR=" + shellq.Quote(a.Addr) + "\nMARK=" + shellq.Quote(a.Mark) + "\nPAGE=" + shellq.Quote(cmp.Or(a.Page, "/")) + "\nSINCE=" + strconv.Itoa(int(whySince.Seconds())) + "\nCODE=" + strconv.Itoa(a.Status) + "\nNET=" + net + "\nPAST=" + past + "\n" + whyScript
}

// AskWhy: один заход только для чтения. Ошибка - *Trouble или отмена; оборванный на середине ответ ошибкой не считается.
func AskWhy(ctx context.Context, q *sshx.Quiet, alias string, to sshx.Target, a WhyAsk) (Why, error) {
	limit := WhyLimit
	if a.Look > 0 {
		limit += whyLonger
	}
	out, said, err := q.ReadHearing(ctx, limit, WhyScript(a), whyReady, a.Ready, alias, to)
	if errors.Is(err, context.Canceled) {
		return Why{}, err
	}
	if !strings.Contains(out, "@@web\n") {
		return Why{}, troubleOf(false, limit, said, err)
	}
	return ParseWhy(out), nil
}
