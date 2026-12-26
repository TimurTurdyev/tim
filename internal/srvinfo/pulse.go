package srvinfo

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	// PulseLimit: сколько ждать один короткий опрос вместе с соединением.
	PulseLimit = 15 * time.Second

	pulseScript = `export LC_ALL=C
echo @@load; cat /proc/loadavg 2>/dev/null
echo @@cores; nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo 2>/dev/null
echo @@mem; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo 2>/dev/null
echo @@df; df -kP / 2>/dev/null
echo @@end
`

	lookLogin = "проверь вход в терминале"
)

// refusals: что пишет ssh, когда соединиться не вышло, и как это сказать. Свой текст, а не его: в нем бывают адреса и
// пути. Сначала то, что без человека не пройдет.
var refusals = []struct {
	said string
	t    Trouble
}{
	{"REMOTE HOST IDENTIFICATION HAS CHANGED", Trouble{Text: "ключ сервера сменился", Fix: "сверь ключ с хозяином сервера, до этого не заходи", Stop: true}},
	{"REVOKED HOST KEY", Trouble{Text: "ключ сервера отозван", Fix: "сверь ключ с хозяином сервера, до этого не заходи", Stop: true}},
	{"Host key verification failed", Trouble{Text: "ключ сервера еще не подтвержден", Fix: "зайди один раз сам и сверь ключ", Stop: true}},
	{"host key is known for", Trouble{Text: "ключ сервера еще не подтвержден", Fix: "зайди один раз сам и сверь ключ", Stop: true}},
	{"Permission denied", Trouble{Text: "вход не разрешен", Fix: "так бывает, если ключ не подошел, закрыт паролем или доступ на сервере закрыли, " + lookLogin, Stop: true}},
	{"Too many authentication failures", Trouble{Text: "вход не разрешен", Fix: "ssh предложил слишком много ключей, " + lookLogin, Stop: true}},
	{"Could not resolve hostname", Trouble{Text: "имя сервера не нашлось"}},
	{"Connection refused", Trouble{Text: "порт SSH не принимает соединения"}},
	{"timed out", Trouble{Text: "соединение не установилось вовремя"}},
	{"not responding", Trouble{Text: "соединение оборвалось"}},
	{"No route to host", Trouble{Text: "до сервера нет пути"}},
	{"Host is down", Trouble{Text: "до сервера нет пути"}},
	{"Network is unreachable", Trouble{Text: "сети нет"}},
	{"Network is down", Trouble{Text: "сети нет"}},
	{"Can't assign requested address", Trouble{Text: "сети нет"}},
	{"Connection reset", Trouble{Text: "соединение оборвалось"}},
	{"Connection closed", Trouble{Text: "соединение оборвалось"}},
	{"onnection aborted", Trouble{Text: "соединение оборвалось"}},
	{"Broken pipe", Trouble{Text: "соединение оборвалось"}},
}

// Pulse: показатели короткого опроса. Чего сервер не отдал или отдал невнятно, о том говорят Has*.
type Pulse struct {
	HasLoad            bool
	Load               float64 // за минуту
	Cores              int     // 0 - неизвестно
	MemUsed, MemTotal  int64
	DiskUsed, DiskSize int64
	DiskPct            int
}

// Trouble: почему показателей нет. Stop - повторять нельзя, нужен человек. In - вход удался, дело не в связи.
type Trouble struct {
	Text, Fix string
	Stop, In  bool
}

func (t *Trouble) Error() string { return t.Text }

// Silent: сервер не ответил на вход совсем, а не отказал.
func (t *Trouble) Silent() bool {
	return !t.Stop && !t.In && (strings.HasPrefix(t.Text, "нет ответа") || t.Text == "соединение не установилось вовремя" || t.Text == "до сервера нет пути")
}

func (p Pulse) HasMem() bool  { return p.MemTotal > 0 }
func (p Pulse) HasDisk() bool { return p.DiskSize > 0 }

// Whole: сервер ответил на все.
func (p Pulse) Whole() bool { return p.HasLoad && p.HasMem() && p.HasDisk() }

// MemPct: занятая доля памяти.
func (p Pulse) MemPct() int {
	return int(math.Round(float64(p.MemUsed) * 100 / float64(max(p.MemTotal, 1))))
}

// LoadLevel, MemLevel и DiskLevel: те же пороги, что у находок полного отчета.
func (p Pulse) LoadLevel() level.Level {
	switch per := p.Load / float64(max(p.Cores, 1)); {
	case p.Cores == 0 || per <= 1:
		return level.OK
	case per <= 2:
		return level.Warn
	}
	return level.Bad
}

func (p Pulse) MemLevel() level.Level {
	if (p.MemTotal-p.MemUsed)*10 < p.MemTotal {
		return level.Warn
	}
	return level.OK
}

func (p Pulse) DiskLevel() level.Level { return byPercent(p.DiskPct, 85, 95) }

// AskPulse: один короткий заход только для чтения. Ошибка - *Trouble или отмена.
func AskPulse(ctx context.Context, q *sshx.Quiet, alias string, to sshx.Target) (Pulse, error) {
	out, said, err := q.Read(ctx, PulseLimit, pulseScript, alias, to)
	if errors.Is(err, context.Canceled) {
		return Pulse{}, err
	}
	return pulseOf(out, said, err)
}

func pulseOf(out, said string, err error) (Pulse, error) {
	lines := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
	if !slices.Contains(lines, "@@end") {
		return Pulse{}, troubleOf(slices.Contains(lines, "@@load"), PulseLimit, said, err)
	}
	p := ParsePulse(out)
	if !p.HasLoad && !p.HasMem() && !p.HasDisk() {
		return p, &Trouble{Text: "вход есть, но показателей сервер не отдал", Fix: "они читаются только у Linux", In: true}
	}
	return p, nil
}

// troubleOf: повторять можно только то, что бывает от сети. Непонятное останавливает: вдруг это отказ. began - сервер уже
// начал отвечать, значит, пустил.
func troubleOf(began bool, limit time.Duration, said string, err error) error {
	code := runner.ExitCode(err)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return &Trouble{Text: "нет ответа " + ui.Short(limit)}
	case began:
		return &Trouble{Text: "ответ оборвался на середине"}
	case errors.Is(err, runner.ErrNoProgram):
		return &Trouble{Text: "ssh на этом компьютере не найден", Fix: "поставь OpenSSH", Stop: true}
	case code < 0 && err != nil:
		return &Trouble{Text: "ssh не запустился или его прервали", Fix: lookLogin, Stop: true}
	case code != 255: // свои ошибки ssh отдает только этим кодом, остальные - команды на сервере
		return &Trouble{Text: "сервер не выполнил команду", Fix: "под этим именем они, похоже, запрещены, " + lookLogin, Stop: true}
	}
	for _, r := range refusals {
		if strings.Contains(said, r.said) {
			t := r.t
			return &t
		}
	}
	return &Trouble{Text: "ssh отказал и не объяснил понятно", Fix: lookLogin, Stop: true}
}

// ParsePulse читает показатели по отдельности: невнятный один не портит остальные.
func ParsePulse(out string) Pulse {
	s := Sections(out)
	var p Pulse
	if f := strings.Fields(first(s["load"])); len(f) > 0 {
		v, err := strconv.ParseFloat(f[0], 64)
		if err == nil && v >= 0 && v < 1e6 {
			p.Load, p.HasLoad = v, true
		}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(first(s["cores"]))); err == nil && n > 0 {
		p.Cores = n
	}
	if total, avail, ok := pulseMem(s["mem"]); ok {
		p.MemTotal, p.MemUsed = total, total-avail
	}
	for _, d := range parseDf(s["df"], 1024) {
		if d.Mount == "/" && d.Size > 0 && d.Used >= 0 && d.Used <= d.Size && d.Pct >= 0 && d.Pct <= 100 {
			p.DiskUsed, p.DiskSize, p.DiskPct = d.Used, d.Size, d.Pct
		}
	}
	return p
}

// pulseMem: без MemAvailable занятое не посчитать, и ноль свободного от его отсутствия надо отличать.
func pulseMem(lines []string) (total, avail int64, ok bool) {
	got := map[string]int64{}
	for _, l := range lines {
		if f := strings.Fields(l); len(f) >= 2 {
			if kb, err := strconv.ParseInt(f[1], 10, 64); err == nil && kb >= 0 && kb < math.MaxInt64/1024 {
				got[f[0]] = kb * 1024
			}
		}
	}
	total, ok1 := got["MemTotal:"]
	avail, ok2 := got["MemAvailable:"]
	return total, avail, ok1 && ok2 && total > 0 && avail <= total
}
