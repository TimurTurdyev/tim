package servers

import (
	"fmt"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/baseline"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// exploreTimeout: nginx -T и счёт журналов за сутки на нагруженном сервере идут дольше обычного отчёта.
const exploreTimeout = 2 * time.Minute

// machinePath: обход, снятый под любым входом, - сайты и пользователи у машины одни.
func machinePath(target string) string {
	return cache.Path(paths.State("servers-explore"), hostKey(target))
}

// collectExplore: сайты и пользователи сервера по ssh; удачный обход - в кэш: из него новое на экране сервера
// и на главном объясняет себя.
func collectExplore(target string) (srvinfo.Explore, error) {
	login := LoginOf(target)
	out, err := runner.OutputStdinWithin(exploreTimeout, srvinfo.ExploreScript(), "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=15", target, "sh -s")
	if !strings.Contains(out, "@@end") {
		if err == nil {
			err = fmt.Errorf("скрипт не дошёл до конца")
		}
		return srvinfo.Explore{}, err
	}
	if LoginOf(target) != login {
		return srvinfo.Explore{}, errMoved
	}
	e := srvinfo.ParseExplore(out, time.Now())
	if !runner.DryRun {
		_ = cache.Store(machinePath(target), e, 0o644)
	}
	keep("servers-explore-login", login, e, time.Now())
	return e, nil
}

// savedExplore: последний обход сайтов и пользователей под этим входом.
func savedExplore(target string) (srvinfo.Explore, time.Time, bool) {
	return recall[srvinfo.Explore]("servers-explore-login", LoginOf(target))
}

// machineExplore: последний обход машины, кто бы на нее ни заходил.
func machineExplore(target string) (srvinfo.Explore, time.Time, bool) {
	e, ok := cache.Load[srvinfo.Explore](machinePath(target))
	return e.Value, e.Fetched, ok
}

// explained: откуда взялось новое, если это видно по обходу, - "FASTPANEL вместе с сайтом simple-talk.ru".
// Объяснённое не беда: на главном оно не висит и отмечать его не нужно.
func explained(target string, it baseline.Item) string {
	if it.Kind != "user" {
		return ""
	}
	return explainedOn(hostKey(target), it)
}

func explainedOn(key string, it baseline.Item) string {
	if it.Kind != "user" {
		return ""
	}
	e, ok := cache.Load[srvinfo.Explore](cache.Path(paths.State("servers-explore"), key))
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(it.Key, " ")
	for _, a := range e.Value.Accounts {
		if a.Name != name || a.By == "" || a.UID == 0 {
			continue
		}
		if len(a.Sites) == 0 {
			return "заведён: " + a.By
		}
		return "заведён " + a.By + " вместе с сайтом " + strings.Join(a.Sites, ", ")
	}
	return ""
}

// unexplained: новое, которое обход не объяснил, - только оно бедой.
func unexplained(target string) []baseline.Item { return unexplainedOn(hostKey(target)) }
