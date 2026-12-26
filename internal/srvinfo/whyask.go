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
)

//go:embed whyapache.sh
var whyApache string

//go:embed whycaddy.sh
var whyCaddy string

//go:embed whylost.sh
var whyLost string

//go:embed why.sh
var whyMain string

// whyScript: сначала функции для отдельных веб-серверов, потом сам ход.
var whyScript = whyApache + whyCaddy + whyLost + whyMain

// WhyAsk: о чем спросить сервер. Page - страница, которую открывали; Status - чем она ответила, 0 - не ответила;
// Blocked - соединиться не вышло, BadCert - не принят сертификат.
type WhyAsk struct {
	Site, Page       string
	Status           int
	Blocked, BadCert bool
	Past             bool // нужны все сбои за сутки, а не нынешний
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
	return "SITE=" + shellq.Quote(a.Site) + "\nPAGE=" + shellq.Quote(cmp.Or(a.Page, "/")) + "\nSINCE=" + strconv.Itoa(int(whySince.Seconds())) + "\nCODE=" + strconv.Itoa(a.Status) + "\nNET=" + net + "\nPAST=" + past + "\n" + whyScript
}

// AskWhy: один заход только для чтения. Ошибка - *Trouble или отмена; оборванный на середине ответ ошибкой не считается.
func AskWhy(ctx context.Context, q *sshx.Quiet, alias string, to sshx.Target, script string) (Why, error) {
	out, said, err := q.Read(ctx, WhyLimit, script, alias, to)
	if errors.Is(err, context.Canceled) {
		return Why{}, err
	}
	if !strings.Contains(out, "@@web\n") {
		return Why{}, troubleOf(false, WhyLimit, said, err)
	}
	return ParseWhy(out), nil
}
