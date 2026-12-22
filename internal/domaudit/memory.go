package domaudit

import (
	"fmt"
	"maps"
	"slices"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
)

// memory: живые имена, которые свои источники находили раньше, - по подписям. Быстрый и ночной сбор берут
// отсюда то, что видит только полный: страницы, сертификаты, размножение.
type memory struct {
	Names map[string][]string `json:"names"`
}

func memoryPath(domain string) string { return cache.Path(paths.State("names", "own"), domain) }

// recall: прошлые находки своих источников снова идут на проверку - с теми же подписями.
func (c *collector) recall() {
	e, ok := cache.Load[memory](memoryPath(c.domain))
	if !ok {
		return
	}
	keep := c.recallable(e.Value)
	for label, names := range e.Value.Names {
		if !slices.Contains(reported, label) {
			continue
		}
		for _, n := range names {
			if keep != nil && !keep[n] {
				c.skipped[label] = append(c.skipped[label], n)
				continue
			}
			c.learn(n, label)
			c.recalled[n] = append(c.recalled[n], label)
		}
	}
}

// recallable: какие из прошлых имен берет быстрый сбор, когда их слишком много; nil - берет все.
func (c *collector) recallable(m memory) map[string]bool {
	if !c.opt.Quick {
		return nil
	}
	all := slices.Compact(slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Values(m.Names))...))))
	if len(all) <= maxQuick {
		return nil
	}
	c.say(fmt.Sprintf("из прошлых находок быстрый разбор проверил %d имен из %d", maxQuick, len(all)))
	keep := map[string]bool{}
	for _, n := range shallow(all, maxQuick) {
		keep[n] = true
	}
	return keep
}

// remember: что из названного своими источниками живо сейчас. Пустой сбор память не трогает: это сбой DNS.
func (c *collector) remember() {
	m := memory{Names: map[string][]string{}}
	for name, labels := range c.from {
		if h := c.hosts[name]; h == nil || len(h.IPs) == 0 {
			continue
		}
		for _, l := range labels {
			if slices.Contains(reported, l) {
				m.Names[l] = append(m.Names[l], name)
			}
		}
	}
	if len(m.Names) == 0 {
		return
	}
	// Пропущенное быстрым сбором не проверяли: забывать его не за что.
	for l, names := range c.skipped {
		m.Names[l] = append(m.Names[l], names...)
	}
	for l, names := range m.Names {
		slices.Sort(names)
		m.Names[l] = slices.Compact(names)
	}
	_ = cache.Store(memoryPath(c.domain), m, 0o600)
}
