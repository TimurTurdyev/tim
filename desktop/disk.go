package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/disk"
	"github.com/TimurTurdyev/tim/internal/diskuse"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sysinfo"
)

const (
	measureLimit = time.Hour
	measureWord  = "measure" // tim-desktop measure: померить диск, ход - строками JSON
	stepEvery    = 200 * time.Millisecond
	accessPage   = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
)

// place: место на диске. Group - номер раздела в groups.
type place struct {
	ID      string      `json:"id"`
	Group   int         `json:"group"`
	Name    string      `json:"name"`
	Show    string      `json:"show,omitempty"`
	Size    int64       `json:"size"`
	Hint    string      `json:"hint,omitempty"`
	Warn    string      `json:"warn,omitempty"`
	Command string      `json:"command,omitempty"`
	Touched int64       `json:"touched,omitempty"`
	Items   []placeItem `json:"items,omitempty"`

	path string
}

type placeItem struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
	Size int64  `json:"size"`
}

type placeGroup struct {
	Title string `json:"title"`
	Total int64  `json:"total"`
}

// measureStep: где сейчас замер.
type measureStep struct {
	Where string `json:"where"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// diskView: последний замер и ход нового. Known - сохраненный замер прочитан или его нет.
type diskView struct {
	Known   bool         `json:"known"`
	At      int64        `json:"at"`
	Took    int          `json:"took"`
	Size    int64        `json:"size"`
	Free    int64        `json:"free"`
	System  int64        `json:"system"`
	Groups  []placeGroup `json:"groups"`
	Places  []place      `json:"places"`
	Notes   []string     `json:"notes"`
	Without []string     `json:"without"`

	Busy    bool        `json:"busy"`
	Started int64       `json:"started"`
	Step    measureStep `json:"step"`
	Error   string      `json:"error,omitempty"`

	stop context.CancelFunc
}

// measure: замер отдельным процессом - его гасят вместе со всеми du.
func measure(out io.Writer) {
	enc := json.NewEncoder(out)
	var last time.Time
	disk.Measure(func(done, total int, where string) {
		if done < total && time.Since(last) < stepEvery {
			return
		}
		last = time.Now()
		_ = enc.Encode(measureStep{Where: where, Done: done, Total: total})
	})
}

// steps разбирает ход замера из вывода процесса.
type steps struct {
	rest []byte
	each func(measureStep)
}

func (s *steps) Write(b []byte) (int, error) {
	s.rest = append(s.rest, b...)
	for {
		i := bytes.IndexByte(s.rest, '\n')
		if i < 0 {
			return len(b), nil
		}
		var m measureStep
		if json.Unmarshal(s.rest[:i], &m) == nil {
			s.each(m)
		}
		s.rest = s.rest[i+1:]
	}
}

func (a *desk) measureDisk() {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	mine := false
	a.change(func(v *view) {
		if !v.Disk.Busy {
			mine = true
			v.Disk.Busy, v.Disk.Started, v.Disk.Step, v.Disk.Error, v.Disk.stop = true, now(), measureStep{}, "", stop
		}
	})
	if !mine {
		return
	}
	self, err := os.Executable()
	if err == nil {
		err = runner.StreamUntil(ctx, measureLimit, paths.Home(), nil, &steps{each: func(m measureStep) {
			a.change(func(v *view) { v.Disk.Step = m })
		}}, self, measureWord)
	}
	if err == nil {
		a.listDisk()
	}
	a.change(func(v *view) {
		v.Disk.Busy, v.Disk.stop = false, nil
		switch {
		case errors.Is(err, context.Canceled):
			v.Disk.Error = "Замер остановлен"
		case err != nil:
			v.Disk.Error = err.Error()
		}
	})
}

func (a *desk) stopMeasure() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.view.Disk.stop != nil {
		a.view.Disk.stop()
	}
}

// listDisk перечитывает сохраненный замер, если он сменился: диск меряют и в терминале.
func (a *desk) listDisk() {
	a.diskMu.Lock()
	defer a.diskMu.Unlock()
	var saved time.Time
	if st, err := os.Stat(diskuse.CachePath()); err == nil {
		saved = st.ModTime()
	}
	a.mu.Lock()
	same := a.view.Disk.Known && saved.Equal(a.diskSaved)
	a.mu.Unlock()
	if same {
		return
	}
	next := diskOf(disk.LastOverview())
	a.diskSaved = saved
	a.change(func(v *view) {
		// Уборка в терминале стирает замер целиком: прошлые места полезнее пустого экрана.
		if next.At == 0 && v.Disk.At > 0 {
			return
		}
		old := v.Disk
		v.Disk = next
		v.Disk.Busy, v.Disk.Started, v.Disk.Step, v.Disk.Error, v.Disk.stop = old.Busy, old.Started, old.Step, old.Error, old.stop
	})
}

func diskOf(o disk.Overview, ok bool) diskView {
	v := diskView{Known: true}
	if !ok {
		if d, have := sysinfo.DataDisk(); have {
			v.Size, v.Free = int64(d.Size), int64(d.Avail)
		}
		return v
	}
	v.At, v.Took, v.Size, v.Free, v.System = o.MeasuredAt.UnixMilli(), int(o.Took.Seconds()), o.Size, o.Avail, o.System
	v.Notes, v.Without = o.Notes, o.Without
	for i, tab := range o.Tabs {
		v.Groups = append(v.Groups, placeGroup{Title: tab.Title, Total: tab.Total})
		for _, r := range tab.Rows {
			p := place{ID: r.Name + " " + r.Path, Group: i, Name: r.Name, Show: r.Show, Size: r.Size, Hint: r.Hint, Warn: r.Warn, Command: r.Cmd}
			if r.Show != "" {
				p.path = r.Path
			}
			if !r.Touched.IsZero() {
				p.Touched = r.Touched.UnixMilli()
			}
			for _, it := range r.Items {
				p.Items = append(p.Items, placeItem{Name: it.Name, Note: it.Note, Size: it.Size})
			}
			v.Places = append(v.Places, p)
		}
	}
	return v
}

func (a *desk) showPlace(id string) {
	a.mu.Lock()
	i := slices.IndexFunc(a.view.Disk.Places, func(p place) bool { return p.ID == id })
	path := ""
	if i >= 0 {
		path = a.view.Disk.Places[i].path
	}
	a.mu.Unlock()
	if path != "" {
		a.failed(a.app.Env.OpenFileManager(path, true))
	}
}

func (a *desk) askAccess() {
	_, err := runner.Output("open", accessPage)
	a.failed(err)
}
