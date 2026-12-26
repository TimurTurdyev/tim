package sites

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/why"
)

// whyLook: сколько смотреть, чем занят сервер, если страница так и не ответила.
const whyLook = 12 * time.Second

// lookAgain просит сервер посмотреть, чем он занят, пока страницу открывают еще раз. Возвращает, чем кончились эти попытки.
func lookAgain(ctx context.Context, r *reach.Result, ask *srvinfo.WhyAsk) (tries func() why.Tries) {
	slow := r.Stop == "" && r.Status < 400
	silent := r.Status == 504 || r.Stop == reach.HTTP && inspect.TimedOut(r.Err)
	if !slow && !silent {
		return func() why.Tries { return why.Tries{} }
	}
	ask.Look = whyLook
	if slow {
		ask.Slow = why.SlowOver(r.First)
		ask.Look = min(whyLook, r.First+6*time.Second)
	}
	ctx, stop := context.WithCancel(ctx)
	var t why.Tries
	var wg sync.WaitGroup
	ask.Ready = func() {
		wg.Go(func() {
			o := reach.Options{Path: ask.Page}
			if a, err := netip.ParseAddr(r.Peer); err == nil {
				o.Lookup = func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{a}, nil }
			}
			t.Again = reach.Run(ctx, r.Host, o)
			if !slow || !why.Opened(t.Again) || t.Again.First >= ask.Slow {
				return
			}
			// Похоже на кэш: с новым параметром в адресе страница соберется заново.
			sep := "?"
			if strings.Contains(o.Path, sep) {
				sep = "&"
			}
			o.Path += sep + "tim=" + strconv.FormatInt(time.Now().Unix(), 10)
			t.Around = reach.Run(ctx, r.Host, o)
		})
	}
	return func() why.Tries {
		stop()
		wg.Wait()
		return t
	}
}
