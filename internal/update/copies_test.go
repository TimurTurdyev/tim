package update

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestPlan(t *testing.T) {
	t.Setenv("HOME", "/Users/anna")
	const own, down = "/Users/anna/Applications/tim.app", "/Users/anna/Downloads/tim-mac/tim.app"
	const temp = "/private/var/folders/x/d/AppTranslocation/1/d/tim.app"
	at := func(path, version string) Copy {
		dir := filepath.Dir(path)
		return Copy{Program: Program{Path: path, Version: version, Window: true}, Home: dir == shared || dir == ownHome()}
	}
	open := func(c Copy) Copy { c.PID = 7; return c }
	blocked := func(c Copy) Copy { c.Blocked = true; return c }
	locked := func(c Copy) Copy { c.Locked = true; return c }
	for name, c := range map[string]struct {
		list     []Copy
		busy     bool   // в общие Программы не поставить
		keep, to string // пусто - делать нечего
		drop     int
		again    bool // открытое окно придется открыть заново
	}{
		"одна в Программах":            {list: []Copy{at(own, "v0.1.0")}},
		"ни одной":                     {},
		"одна, и та не откроется":      {list: []Copy{blocked(at("/Applications/tim.app", "v0.1.0"))}},
		"чужая и своя не мешают":       {list: []Copy{locked(at("/Applications/tim.app", "v0.1.0")), at(own, "v0.1.0")}, busy: true},
		"через sh, мышкой и tim 2":     {[]Copy{at(own, "v0.1.0"), blocked(at("/Applications/tim.app", "v0.1.0")), at("/Applications/tim 2.app", "9da05e5")}, false, own, "/Applications/tim.app", 2, false},
		"общие Программы закрыты":      {[]Copy{at(own, "v0.1.0"), at("/Applications/tim 2.app", "v0.1.0")}, true, own, own, 1, false},
		"новее стоящая":                {[]Copy{at("/Applications/tim.app", "v0.1.0"), at("/Applications/tim 2.app", "v0.2.0")}, false, "/Applications/tim 2.app", "/Applications/tim.app", 1, false},
		"открыта старая, новее другая": {[]Copy{open(at(own, "v0.1.0")), at("/Users/anna/Applications/tim 2.app", "v0.2.0")}, true, "/Users/anna/Applications/tim 2.app", own, 1, true},
		"открыта остающаяся":           {[]Copy{open(at(own, "v0.1.0")), at(down, "")}, false, own, own, 1, false},
		"архив в Загрузках":            {[]Copy{at(own, "v0.1.0"), at(down, "v0.2.0")}, false, own, own, 1, false},
		"открыта новая из Загрузок":    {[]Copy{at(own, "v0.1.0"), open(at(down, "v0.2.0"))}, false, down, "/Applications/tim.app", 1, true},
		"открыта только из Загрузок":   {[]Copy{open(at(down, "v0.2.0"))}, false, down, "/Applications/tim.app", 0, true},
		"временная копия macOS":        {[]Copy{at(down, "v0.2.0"), open(at(temp, "v0.2.0"))}, false, temp, "/Applications/tim.app", 1, true},
		"скачана, но не открыта":       {list: []Copy{at(down, "v0.2.0")}},
	} {
		got, ok := plan(c.list, !c.busy)
		switch {
		case ok != (c.keep != ""):
			t.Errorf("%s: есть что делать - %v", name, ok)
		case ok && (got.Keep.Path != c.keep || got.To != c.to || len(got.Drop) != c.drop):
			t.Errorf("%s: остается %s в %s, лишних %d", name, got.Keep.Path, got.To, len(got.Drop))
		case slices.ContainsFunc(c.list, got.Moves) != c.again:
			t.Errorf("%s: открывать заново - жду %v", name, c.again)
		}
	}
}

func TestOutside(t *testing.T) {
	found := "/Users/anna/Applications/tim.app   kMDItemVersion = v0.1.0\n" +
		"/Users/anna/Downloads/tim mac 2/tim.app   kMDItemVersion = 9da05e5\n" +
		"/Users/anna/.Trash/tim.app   kMDItemVersion = v0.1.0\n" +
		"/Volumes/Backup/anna/tim.app   kMDItemVersion = v0.1.0\n" +
		"/Users/anna/Desktop/tim.app   kMDItemVersion = (null)\n"
	got := outside(found, "/Users/anna")
	if len(got) != 2 || got[0].Path != "/Users/anna/Downloads/tim mac 2/tim.app" || got[0].Version != "9da05e5" || got[1].Version != "" {
		t.Errorf("%+v", got)
	}
}
