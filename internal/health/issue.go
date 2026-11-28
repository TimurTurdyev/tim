package health

import "time"

// Issue: проблема одного сайта или сервера и когда ее увидели. News - перемена с прошлого раза,
// а не постоянная находка.
type Issue struct {
	Object string
	Check  Check
	At     time.Time
	News   bool
}

// Known: что известно о списке сайтов или серверов из кэша, без новых запросов.
type Known struct {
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
