package sshx

import (
	"context"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/runner"
)

// quietConf стоит перед настройками человека, а у ssh действует первое найденное значение. Файл, а не -o: только он
// доходит и до промежуточных серверов из ProxyJump. Ключи хостов не записываются, вопросов нет, фон не остается.
const quietConf = `BatchMode yes
StrictHostKeyChecking yes
UpdateHostKeys no
NumberOfPasswordPrompts 0
ConnectTimeout 10
ConnectionAttempts 1
ServerAliveInterval 5
ServerAliveCountMax 2
ControlMaster no
ControlPath none
ClearAllForwardings yes
ForwardAgent no
ForwardX11 no
PermitLocalCommand no
RemoteCommand none
RequestTTY no
LogLevel ERROR
Include ~/.ssh/config
Include /etc/ssh/ssh_config
`

// addressLike: такой адрес ssh не разберет как-то иначе, чем мы.
var addressLike = regexp.MustCompile(`^[A-Za-z0-9_:][A-Za-z0-9._:%-]*$`)

// Quiet: заходы, которые ни о чем не спрашивают и ничего после себя не оставляют.
type Quiet struct{ conf string }

// OpenQuiet готовит настройки; после работы - Close.
func OpenQuiet() (*Quiet, error) {
	f, err := os.CreateTemp("", "tim-ssh-*")
	if err != nil {
		return nil, err
	}
	q := &Quiet{f.Name()}
	_, err = f.WriteString(quietConf)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		q.Close()
		return nil, err
	}
	return q, nil
}

func (q *Quiet) Close() { _ = os.Remove(q.conf) }

// Where: куда ведет имя при тех же настройках, с которыми пойдет заход. false - ssh не сказал или сказал необычное.
func (q *Quiet) Where(ctx context.Context, alias string) (Target, bool) {
	out, _, err := runner.Ask(ctx, 10*time.Second, "", "ssh", "-G", "-F", q.conf, "--", alias)
	if err != nil {
		return Target{}, false
	}
	t := targetOf(out)
	return t, addressLike.MatchString(t.Host) && t.User != "" && t.Port != ""
}

// Read выполняет скрипт на проверенной цели. Имя остается ради остальных настроек, но увести в другое место уже не может.
func (q *Quiet) Read(ctx context.Context, limit time.Duration, script, alias string, to Target) (out, said string, err error) {
	return q.ReadHearing(ctx, limit, script, "", nil, alias, to)
}

// ReadHearing: то же, но heard зовется, как только скрипт напечатал строку mark.
func (q *Quiet) ReadHearing(ctx context.Context, limit time.Duration, script, mark string, heard func(), alias string, to Target) (out, said string, err error) {
	return runner.AskHearing(ctx, limit, script, mark, heard, "ssh", "-T", "-F", q.conf, "-l", to.User, "-p", to.Port,
		"-o", "HostName="+strings.ReplaceAll(to.Host, "%", "%%"), "--", alias, "sh -s")
}
