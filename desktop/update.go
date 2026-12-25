package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/update"
)

const (
	releasesPage = "https://github.com/TimurTurdyev/tim/releases/latest"
	updateEvery  = 24 * time.Hour
	updateTick   = time.Hour
	updateAsk    = 30 * time.Second
	// leaveWithin: столько выход ждет, пока отмененная загрузка уберет за собой.
	leaveWithin = 3 * time.Second
	// reopenWithin: просьба о перезапуске забывается, если человек тогда передумал выходить.
	reopenWithin = 2 * time.Minute
)

// Что сейчас с обновлением; пусто - ничего не идет.
const (
	updateLook = "look"
	updateLoad = "load"
	updateDone = "done" // новое на месте, работает еще прежнее
)

// updateView: версия окна и новая, если вышла. Own - окно ставит ее само.
type updateView struct {
	Version string `json:"version"`
	Latest  string `json:"latest,omitempty"`
	Own     bool   `json:"own"`
	State   string `json:"state,omitempty"`
	Share   int    `json:"share"`
}

// updates: откуда новые версии и как их ставить.
type updates struct {
	version  string
	bundle   string // папка tim.app; пусто - окно собрано иначе и само себя не меняет
	latest   func(ctx context.Context) (release.Release, error)
	install  func(ctx context.Context, rel release.Release, progress func(done, total int64)) (left string, err error)
	copies   func() []update.Copy
	tidy     func(update.Tidy) error
	turn     sync.Mutex // обновление и уборка копий меняют одни и те же папки
	reopen   func(bundle string) error
	reopenAt atomic.Int64
	job      atomic.Pointer[updateJob]

	found release.Release // под desk.mu
}

// updateJob: идущая загрузка. stop отменяет ее, done закрывается, когда лишних файлов уже нет.
type updateJob struct {
	stop context.CancelFunc
	done chan struct{}
}

func (u *updates) first() updateView {
	return updateView{Version: (&app.Env{Version: u.version}).Build(), Own: u.bundle != ""}
}

// leave: окно закрывается. Начатая замена успевает закончиться, загрузка - нет. Новое открывать должен кто-то другой:
// двух tim сразу не бывает.
func (u *updates) leave() {
	if job := u.job.Load(); job != nil {
		job.stop()
		select {
		case <-job.done:
		case <-time.After(leaveWithin):
		}
	}
	if at := u.reopenAt.Load(); at > 0 && now()-at < reopenWithin.Milliseconds() {
		_ = u.reopen(u.bundle)
	}
}

func updatePath() string { return paths.State("release.json") }

// watchUpdates раз в сутки спрашивает GitHub, не вышла ли новая версия. Нет сети - промолчит.
func (a *desk) watchUpdates() {
	for {
		a.lookUpdate(false)
		time.Sleep(updateTick)
	}
}

// lookUpdate ищет новую версию; asked - человек нажал сам и ждет ответа.
func (a *desk) lookUpdate(asked bool) {
	if !a.updateTurn(updateLook, asked) {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), updateAsk)
	defer stop()
	ttl := updateEvery
	if asked {
		ttl = 0
	}
	var fail error
	rel, err := cache.Get(updatePath(), ttl, func() (release.Release, error) {
		rel, err := a.updates.latest(ctx)
		fail = err
		return rel, err
	})
	newer := err == nil && release.Newer(rel.Tag, a.updates.version)
	a.change(func(v *view) {
		if v.Update.State = ""; newer {
			v.Update.Latest, a.updates.found = rel.Tag, rel
		}
	})
	switch {
	case !asked:
	case fail != nil && strings.Contains(fail.Error(), "404"):
		a.say("Релизов еще нет")
	case fail != nil:
		a.say("Не узнать, есть ли новая версия: " + fail.Error())
	case !newer:
		a.say("Новее этой версии нет")
	}
}

// updateTurn занимает строку обновления; false - там уже что-то идет или ждет перезапуска.
func (a *desk) updateTurn(state string, show bool) bool {
	free := false
	turn := func(v *view) {
		if free = v.Update.State == ""; free {
			v.Update.State, v.Update.Share = state, 0
		}
	}
	if show {
		a.change(turn)
		return free
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	turn(&a.view)
	return free
}

// runUpdate скачивает и ставит найденное; прежнее окно работает дальше до перезапуска.
func (a *desk) runUpdate() {
	a.mu.Lock()
	rel := a.updates.found
	a.mu.Unlock()
	if !a.updates.turn.TryLock() {
		return
	}
	defer a.updates.turn.Unlock()
	if rel.Tag == "" || a.updates.bundle == "" || !a.updateTurn(updateLoad, true) {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	job := &updateJob{stop: stop, done: make(chan struct{})}
	a.updates.job.Store(job)
	share := 0
	left, err := a.updates.install(ctx, rel, func(done, total int64) {
		if next := int(done * 100 / max(total, 1)); next > share {
			share = min(next, 100)
			a.change(func(v *view) { v.Update.Share = share })
		}
	})
	close(job.done)
	a.change(func(v *view) {
		if v.Update.State = updateDone; err != nil {
			v.Update.State = ""
		}
	})
	switch {
	case err != nil:
		a.result("Обновление не удалось", "Работает прежняя версия.\n\n"+err.Error())
	case left != "":
		a.result("Окно обновлено, tim в терминале - нет", "Нет прав менять "+left+".")
	}
}

// ownBundle: tim.app, из которой открыто это окно.
func ownBundle() string {
	exe, err := os.Executable()
	if err != nil || !isMac {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	return update.Origin(update.Bundle(exe))
}

// takeOver просит старое окно выйти: пока оно работает, вместо открытой новой версии показывалось бы оно.
func takeOver() {
	for _, pid := range update.Outdated(cmd.Version(), ownBundle()) {
		update.CloseWindow(pid)
	}
}

// installFor: вместе с окном меняется и tim, который стоит в PATH, если он старее. left - где он остался прежним,
// потому что прав на него нет.
func installFor(bundle string) func(context.Context, release.Release, func(done, total int64)) (string, error) {
	return func(ctx context.Context, rel release.Release, progress func(done, total int64)) (left string, err error) {
		window, ok := update.Window(bundle)
		if !ok {
			return "", errors.New("рядом с этим окном нет его описания: поставь tim заново")
		}
		all := []update.Program{window}
		if p, ok := update.Command(); ok {
			open, locked := update.Allowed(update.Stale([]update.Program{p}, rel.Tag))
			all = append(all, open...)
			if len(locked) > 0 {
				left = paths.Show(p.Path)
			}
		}
		return left, update.Install(ctx, rel, update.Stale(all, rel.Tag), progress)
	}
}

// reopen ждет, пока эта программа выйдет, и открывает новую.
func reopen(bundle string) error {
	wait := `i=0; while [ $i -lt 100 ] && kill -0 "$1" 2>/dev/null; do sleep 0.2; i=$((i+1)); done; exec open "$2"`
	c := exec.Command("/bin/sh", "-c", wait, "tim-reopen", strconv.Itoa(os.Getpid()), bundle)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}
