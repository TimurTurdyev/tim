package main

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/TimurTurdyev/tim/internal/safefile"
	"github.com/TimurTurdyev/tim/internal/sites"
)

type siteAnswer struct {
	Plan    *sites.ListPlan `json:"plan,omitempty"`
	Done    *safefile.Done  `json:"done,omitempty"`
	Note    string          `json:"note,omitempty"`
	Error   string          `json:"error,omitempty"`
	Changed bool            `json:"changed,omitempty"`
}

type dailyAnswer struct {
	State sites.Daily `json:"state"`
	Error string      `json:"error,omitempty"`
}

// siteEdit: сначала разница, потом запись ровно ее - по коду из ответа. Сеть здесь не трогается.
func (a *desk) siteEdit(w http.ResponseWriter, r *http.Request) {
	q := form(w, r)
	host, was, code := q.Get("host"), q.Get("was"), q.Get("code")
	var out siteAnswer
	if code == "" {
		p, err := sites.PlanList(host, was)
		if out.Plan = &p; err != nil {
			out = siteAnswer{Error: err.Error()}
		}
		answer(w, out)
		return
	}
	d, err := sites.ApplyList(host, was, code)
	if d.Restore == "" && err != nil {
		answer(w, siteAnswer{Error: err.Error(), Changed: errors.Is(err, safefile.ErrChanged)})
		return
	}
	out.Done, out.Note = &d, sites.ListRestoreNote
	if d.Backup == "" {
		out.Note = "уберет файл настроек, который tim только что создал"
	}
	if err != nil {
		out.Error = err.Error()
	}
	_, _ = a.listSites()
	answer(w, out)
}

// form: поля из тела. В строку адреса введенное не попадает: вместо имени могли вставить ссылку с ключом.
func form(w http.ResponseWriter, r *http.Request) url.Values { return formUpTo(w, r, 16<<10) }

func formUpTo(w http.ResponseWriter, r *http.Request, limit int64) url.Values {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	_ = r.ParseForm()
	return r.PostForm
}

// dailyEdit: do=on или off меняет расписание, без него только показывает. code - отпечаток того, что было на экране.
func (a *desk) dailyEdit(w http.ResponseWriter, r *http.Request) {
	a.dailyMu.Lock()
	defer a.dailyMu.Unlock()
	q := form(w, r)
	var err error
	switch q.Get("do") {
	case "":
	case "off":
		err = sites.DailyOff(q.Get("code"))
	case "on":
		var program string
		if program, err = sites.InstalledProgram(); err == nil {
			err = sites.DailyOn(program, q.Get("at"), q.Get("code"))
		}
	default:
		err = errors.New("такого действия нет")
	}
	out := dailyAnswer{State: sites.DailyState()}
	if err != nil {
		out.Error = err.Error()
	}
	a.change(func(v *view) { v.Daily = &out.State })
	answer(w, out)
}

func (a *desk) loadDaily() {
	a.dailyMu.Lock()
	defer a.dailyMu.Unlock()
	d := sites.DailyState()
	a.change(func(v *view) { v.Daily = &d })
}
