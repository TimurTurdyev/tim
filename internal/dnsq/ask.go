package dnsq

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/TimurTurdyev/tim/internal/webnet"
)

// askTries: сроки попыток у одного резолвера; второй должен успеть ответить в тот же общий срок.
var askTries = []time.Duration{700 * time.Millisecond, 1300 * time.Millisecond}

// Reply: ответ публичного DNS на один вопрос. Пустой Records - записи нет, и это тоже ответ.
type Reply struct {
	Missing bool   // такого имени нет вовсе
	Zone    string // в какой зоне живет имя; известна, только если записи нет
	Records []dnsmessage.Resource
}

// CodeError: резолвер ответил, но не записями, а отказом.
type CodeError struct{ Code dnsmessage.RCode }

func (e CodeError) Error() string {
	return "DNS ответил ошибкой " + strings.TrimPrefix(e.Code.String(), "RCode")
}

// Ask спрашивает публичные резолверы по очереди. В отличие от Query, отказ здесь ошибка, а не пустой ответ, и ctx
// обрывает вопрос сразу.
func Ask(ctx context.Context, name string, t dnsmessage.Type) (Reply, error) {
	msg, err := wrap(name, t, true, true, false)
	if err != nil {
		return Reply{}, err
	}
	if fake := webnet.FakeDNS(); fake != nil {
		return readAnswer(fake(ctx, msg))
	}
	if Hijacked() {
		return readAnswer(overHTTPS(ctx, msg))
	}
	var refusal, last error = nil, errNoResolvers
	for _, server := range Resolvers {
		r, err := readAnswer(converse(ctx, server, msg))
		if err == nil {
			return r, nil
		}
		if ctx.Err() != nil {
			return Reply{}, ctx.Err()
		}
		if _, ok := errors.AsType[CodeError](err); ok {
			refusal = err
		}
		last = err
	}
	if refusal != nil {
		return Reply{}, refusal
	}
	return Reply{}, last
}

// converse: вопрос по UDP, обрезанный ответ - заново по TCP. Отмена ctx закрывает соединение.
func converse(ctx context.Context, server string, msg []byte) ([]byte, error) {
	conn, stop, err := dialFor(ctx, "udp", server)
	if err != nil {
		return nil, err
	}
	defer stop()
	last := context.DeadlineExceeded
	for _, wait := range fitting(ctx, askTries) {
		_ = conn.SetDeadline(time.Now().Add(wait))
		if _, err := conn.Write(msg); err != nil {
			last = err
			continue
		}
		resp, err := readReply(conn, msg)
		if err != nil {
			last = err
			continue
		}
		if truncated(resp) {
			return longer(ctx, server, msg)
		}
		return resp, nil
	}
	return nil, last
}

func longer(ctx context.Context, server string, msg []byte) ([]byte, error) {
	conn, stop, err := dialFor(ctx, "tcp", server)
	if err != nil {
		return nil, fmt.Errorf("ответ по UDP обрезан, а по TCP сервер недоступен: %w", err)
	}
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(tcpWait))
	if _, err := conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(msg))), msg...)); err != nil {
		return nil, err
	}
	var length [2]byte
	if _, err := io.ReadFull(conn, length[:]); err != nil {
		return nil, err
	}
	resp := make([]byte, binary.BigEndian.Uint16(length[:]))
	if _, err := io.ReadFull(conn, resp); err != nil {
		return nil, err
	}
	if !matches(msg, resp) {
		return nil, errors.New("по TCP пришел ответ на другой вопрос")
	}
	return resp, nil
}

func dialFor(ctx context.Context, network, server string) (net.Conn, func(), error) {
	conn, err := open(Control())(tcpWait).DialContext(ctx, network, server)
	if err != nil {
		return nil, nil, err
	}
	free := context.AfterFunc(ctx, func() { _ = conn.Close() })
	return conn, func() { free(); _ = conn.Close() }, nil
}

func readAnswer(msg []byte, err error) (Reply, error) {
	if err != nil {
		return Reply{}, err
	}
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil {
		return Reply{}, err
	}
	if h.RCode != dnsmessage.RCodeSuccess && h.RCode != dnsmessage.RCodeNameError {
		return Reply{}, CodeError{h.RCode}
	}
	if err := p.SkipAllQuestions(); err != nil {
		return Reply{}, err
	}
	out := Reply{Missing: h.RCode == dnsmessage.RCodeNameError}
	if out.Records, err = p.AllAnswers(); err != nil {
		return Reply{}, err
	}
	authority, _ := p.AllAuthorities()
	for _, r := range authority {
		if r.Header.Type == dnsmessage.TypeSOA {
			out.Zone = lower(r.Header.Name)
		}
	}
	return out, nil
}
