package servers

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/sshx"
)

const (
	// beatsMax: сколько последних замеров помнит сеанс.
	beatsMax = 60
	// pulseTick: как часто сеанс смотрит на часы и на список входов.
	pulseTick = 500 * time.Millisecond
	// dozed: ответ, который шел дольше предела на столько, пережил сон компьютера.
	dozed = 20 * time.Second
	// partWait: сколько ждать на прощание, пока ssh точно не станет.
	partWait = 1500 * time.Millisecond

	noWhere = "ssh не сказал понятно, куда ведет "
)

var (
	// PulseEvery: как часто можно спрашивать сервер.
	PulseEvery = []time.Duration{30 * time.Second, time.Minute, 5 * time.Minute}
	// PulsePace: сколько ждать до следующего захода. Проверочная сборка окна здесь торопится.
	PulsePace = func(every time.Duration) time.Duration { return every }
)

// Beat: один замер. Trouble - почему его нет.
type Beat struct {
	At      time.Time // когда спросили
	Took    time.Duration
	Pulse   srvinfo.Pulse
	Trouble *srvinfo.Trouble
}

// Linked: вход по SSH удался, даже если показателей не дали.
func (b Beat) Linked() bool { return b.Trouble == nil || b.Trouble.In }

// Watched: что наблюдение знает сейчас. Новый запуск начинает все заново.
type Watched struct {
	Every   time.Duration
	Run     int // какой это запуск
	On      bool
	Started time.Time
	Ended   time.Time
	Why     string // почему остановилось само
	Entry   string // как вход был записан, когда начинали
	Login   string // куда ведет вход
	Asking  time.Time
	Next    time.Time
	Count   int // сколько раз спросили
	Fails   int // сколько из них без связи
	Last    Beat
	Beats   []Beat // новые первыми

	// Последние известные показатели: каждый со своим временем, в ответе бывает не все.
	Load, Mem, Disk Beat

	Missed int           // неудач связи подряд
	Lost   time.Time     // когда связь пропала в последний раз
	Gap    time.Duration // сколько ее не было, если она вернулась
	Back   bool          // вернулась именно с последним ответом
}

// Follow: наблюдение за одним сервером, пока открыт его экран. Все в памяти; вход не меняется, замеры друг друга ждут.
type Follow struct {
	Alias string
	tell  func()

	mu   sync.Mutex
	now  Watched
	stop context.CancelFunc
	gone chan struct{} // закрыт, когда от запуска ничего не осталось
}

// visit: что проверено при запуске и чем заходить.
type visit struct {
	run    int
	listed string // как вход записан
	to     sshx.Target
	ssh    *sshx.Quiet
}

// NewFollow готовит наблюдение, но не начинает. tell зовется после каждой перемены, из любой горутины.
func NewFollow(alias string, tell func()) *Follow {
	return &Follow{Alias: alias, tell: tell, now: Watched{Every: PulseEvery[0]}}
}

// See: снимок для показа.
func (f *Follow) See() Watched {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.now
	out.Beats = slices.Clone(out.Beats)
	return out
}

// Pick меняет интервал, пока наблюдение не идет.
func (f *Follow) Pick(every time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.now.On && slices.Contains(PulseEvery, every) {
		f.now.Every = every
	}
}

// Next останавливает это наблюдение и готовит следующее, за другим сервером: оно не начнет, пока от этого что-то осталось.
func (f *Follow) Next(alias, why string) *Follow {
	f.Halt(why)
	f.mu.Lock()
	defer f.mu.Unlock()
	return &Follow{Alias: alias, tell: f.tell, gone: f.gone, now: Watched{Every: f.now.Every, Run: f.now.Run}}
}

// Start начинает наблюдение; уже идущее не трогает. entry и login - что человек видел, когда начинал: если вход с тех пор
// записан иначе или ведет не туда, заходов не будет. login пуст - цель до запуска не показывали.
func (f *Follow) Start(entry, login string) {
	f.mu.Lock()
	if f.now.On || runner.DryRun {
		f.mu.Unlock()
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	before := f.gone
	f.stop, f.gone = stop, make(chan struct{})
	f.now = Watched{Every: f.now.Every, Run: f.now.Run + 1, On: true, Started: wall(), Entry: entry}
	go f.follow(ctx, visit{run: f.now.Run, listed: entry}, login, f.now.Every, before, f.gone)
	f.mu.Unlock()
	f.tell()
}

// Halt останавливает сразу: начатый заход обрывается, его ответ не нужен. why пусто - остановил человек.
func (f *Follow) Halt(why string) { f.end(f.See().Run, why) }

// Leave останавливает и недолго ждет, чтобы после экрана или программы не осталось ssh.
func (f *Follow) Leave(why string) {
	f.Halt(why)
	f.mu.Lock()
	gone := f.gone
	f.mu.Unlock()
	if gone == nil {
		return
	}
	select {
	case <-gone:
	case <-time.After(partWait):
	}
}

func (f *Follow) end(run int, why string) {
	if f.mine(run, func() {
		f.now.On, f.now.Why, f.now.Ended, f.now.Asking = false, why, wall(), time.Time{}
		f.stop()
	}) {
		f.tell()
	}
}

// mine меняет сеанс, только если запуск run еще идет.
func (f *Follow) mine(run int, change func()) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.now.On || f.now.Run != run {
		return false
	}
	change()
	return true
}

func (f *Follow) follow(ctx context.Context, v visit, login string, every time.Duration, before <-chan struct{}, gone chan<- struct{}) {
	defer close(gone)
	run := v.run
	if before != nil {
		<-before
	}
	if ctx.Err() != nil {
		return
	}
	// Чем бы ни кончилось, сеанс не остается идущим без опроса.
	defer f.end(run, "наблюдение прервалось")
	why := FollowBlock(f.Alias)
	if why == "" {
		why = changed(f.Alias, v.listed)
	}
	if why != "" {
		f.end(run, why)
		return
	}
	var err error
	if v.ssh, err = sshx.OpenQuiet(); err != nil {
		f.end(run, "не записался временный файл с настройками ssh")
		return
	}
	defer v.ssh.Close()
	var ok bool
	if v.to, ok = v.ssh.Where(ctx, f.Alias); !ok {
		f.end(run, noWhere+f.Alias)
		return
	}
	if !f.mine(run, func() { f.now.Login = loginAt(v.to) }) {
		return
	}
	if login != "" && login != loginAt(v.to) {
		f.end(run, elsewhere(f.Alias))
		return
	}
	var guard sync.WaitGroup
	defer guard.Wait()
	watch, enough := context.WithCancel(ctx)
	defer enough()
	guard.Go(func() { f.guard(watch, v) })
	tick := time.NewTicker(min(pulseTick, every))
	defer tick.Stop()
	// По настенным часам, а не таймером: во сне таймер стоит, и после него данные устарели бы молча.
	next := wall()
	for {
		if now := wall(); !now.Before(next) || next.Sub(now) > every {
			if !f.ask(ctx, v) {
				return
			}
			next = wall().Add(PulsePace(every))
			if !f.mine(run, func() { f.now.Next = next }) {
				return
			}
			f.tell()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// ask: один замер. Вход сверяется до и после: запись могли поправить, пока сервер думал. false - наблюдение кончилось.
func (f *Follow) ask(ctx context.Context, v visit) bool {
	run := v.run
	if !f.same(ctx, v) || !f.mine(run, func() { f.now.Asking = wall() }) {
		return false
	}
	f.tell()
	b := Beat{At: wall()}
	p, err := srvinfo.AskPulse(ctx, v.ssh, f.Alias, v.to)
	b.Pulse, b.Took = p, wall().Sub(b.At)
	if ctx.Err() != nil || !f.same(ctx, v) {
		return false
	}
	if b.Took > srvinfo.PulseLimit+dozed {
		return f.mine(run, func() { f.now.Asking = time.Time{} })
	}
	if err != nil && !errors.As(err, &b.Trouble) {
		return false
	}
	if !f.mine(run, func() { f.now.take(b) }) {
		return false
	}
	if b.Trouble != nil && b.Trouble.Stop {
		f.end(run, b.Trouble.Text)
		return false
	}
	return true
}

func (w *Watched) take(b Beat) {
	w.Asking, w.Last = time.Time{}, b
	w.Count++
	w.Back = b.Linked() && w.Missed > 0
	switch {
	case !b.Linked():
		if w.Missed == 0 {
			w.Lost, w.Gap = b.At, 0
		}
		w.Missed++
		w.Fails++
	case w.Missed > 0:
		w.Missed, w.Gap = 0, b.At.Sub(w.Lost)
	}
	if b.Trouble == nil {
		for _, one := range []struct {
			has bool
			to  *Beat
		}{{b.Pulse.HasLoad, &w.Load}, {b.Pulse.HasMem(), &w.Mem}, {b.Pulse.HasDisk(), &w.Disk}} {
			if one.has {
				*one.to = b
			}
		}
	}
	w.Beats = slices.Insert(w.Beats, 0, b)
	w.Beats = w.Beats[:min(len(w.Beats), beatsMax)]
}

// guard: запись или отметку могли поменять и посреди захода, ждать его конца незачем.
func (f *Follow) guard(ctx context.Context, v visit) {
	mark := LoginsStamp()
	for {
		// Сверка и сразу: правка могла успеть до первой отметки.
		if why := changed(f.Alias, v.listed); why != "" {
			f.end(v.run, why)
			return
		}
		for now := mark; now == mark; now = LoginsStamp() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pulseTick):
			}
		}
		mark = LoginsStamp()
	}
}

// same: вход ведет туда же, куда при запуске, при тех же настройках, с которыми идет заход.
func (f *Follow) same(ctx context.Context, v visit) bool {
	why := changed(f.Alias, v.listed)
	if why == "" {
		switch to, ok := v.ssh.Where(ctx, f.Alias); {
		case !ok:
			why = noWhere + f.Alias
		case to != v.to:
			why = elsewhere(f.Alias)
		}
	}
	if ctx.Err() != nil {
		return false
	}
	if why != "" {
		f.end(v.run, why)
	}
	return why == ""
}

func wall() time.Time { return time.Now().Round(0) }
