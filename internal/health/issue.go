package health

import (
	"slices"
	"time"
)

// Issue: проблема одного сайта или сервера и когда ее увидели. News - перемена с прошлого раза,
// а не постоянная находка.
type Issue struct {
	Object string
	Check  Check
	At     time.Time
	News   bool
}

// Fact: что известно об объекте помимо бед. Пустой Text - данных нет.
type Fact struct{ Name, Text string }

// Object: сайт или сервер из списка; нулевое At - его еще не проверяли.
type Object struct {
	Name  string
	At    time.Time
	Facts []Fact
}

// Partial: проверяли, но узнали не все.
func (o Object) Partial() bool {
	return slices.ContainsFunc(o.Facts, func(f Fact) bool { return f.Text == "" })
}

// Known: что известно о списке сайтов или серверов из кэша, без новых запросов.
type Known struct {
	Objects []Object
	Issues  []Issue
	Total   int
	Checked int
	Oldest  time.Time
	Newest  time.Time
}

// Seen учитывает проверенный объект.
func (k *Known) Seen(at time.Time) {
	k.Checked++
	if k.Oldest.IsZero() || at.Before(k.Oldest) {
		k.Oldest = at
	}
	if at.After(k.Newest) {
		k.Newest = at
	}
}
