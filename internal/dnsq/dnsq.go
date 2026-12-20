// Package dnsq: запросы DNS, которых нет в net: CAA, признак DNSSEC, зона имени; путь - обычный, DoH или с интерфейса.
package dnsq

import (
	"context"
	"math/rand/v2"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// Resolvers: проверяют DNSSEC сами и ставят бит AD. Системный резолвер, особенно за VPN, может этого не делать.
var Resolvers = []string{"1.1.1.1:53", "8.8.8.8:53"}

// TypeCAA: в dnsmessage такого вопроса нет.
const TypeCAA dnsmessage.Type = 257

// Answer: ответ на запрос - записи и проверена ли подпись.
type Answer struct {
	Authentic bool
	Records   []dnsmessage.Resource
}

func query(server, name string, t dnsmessage.Type) (Answer, error) {
	msg, err := build(name, t)
	if err != nil {
		return Answer{}, err
	}
	var resp []byte
	if Hijacked() {
		resp, err = overHTTPS(context.Background(), msg)
	} else {
		resp, err = ask(open(Control()), server, msg, tries)
	}
	if err != nil {
		return Answer{}, err
	}
	var p dnsmessage.Parser
	h, err := p.Start(resp)
	if err != nil {
		return Answer{}, err
	}
	_ = p.SkipAllQuestions()
	ans, err := p.AllAnswers()
	if err != nil {
		return Answer{}, err
	}
	return Answer{Authentic: h.AuthenticData, Records: ans}, nil
}

func build(name string, t dnsmessage.Type) ([]byte, error) {
	return compose(name, t, true, true)
}

// compose: signed добавляет EDNS с битом DO - без него резолвер не скажет, проверена ли подпись.
func compose(name string, t dnsmessage.Type, recurse, signed bool) ([]byte, error) {
	return wrap(name, t, recurse, signed, signed)
}

// wrap: wide разрешает ответ длиннее 512 байт, signed просит еще и подписи.
func wrap(name string, t dnsmessage.Type, recurse, wide, signed bool) ([]byte, error) {
	n, err := dnsmessage.NewName(strings.TrimSuffix(name, ".") + ".")
	if err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: uint16(rand.IntN(1 << 16)), RecursionDesired: recurse})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: n, Type: t, Class: dnsmessage.ClassINET}); err != nil {
		return nil, err
	}
	if !wide {
		return b.Finish()
	}
	if err := b.StartAdditionals(); err != nil {
		return nil, err
	}
	var opt dnsmessage.ResourceHeader
	if err := opt.SetEDNS0(1232, dnsmessage.RCodeSuccess, signed); err != nil {
		return nil, err
	}
	if err := b.OPTResource(opt, dnsmessage.OPTResource{}); err != nil {
		return nil, err
	}
	return b.Finish()
}

// Query спрашивает резолверы по очереди, пока один не ответит.
func Query(name string, t dnsmessage.Type) (Answer, error) {
	var last error
	for _, s := range Resolvers {
		a, err := query(s, name, t)
		if err == nil {
			return a, nil
		}
		last = err
	}
	if last == nil {
		last = errNoResolvers
	}
	return Answer{}, last
}

// ParseCAA разбирает данные записи CAA: флаги, длина метки, метка, значение.
func ParseCAA(data []byte) (tag, value string, ok bool) {
	if len(data) < 2 {
		return "", "", false
	}
	n := int(data[1])
	if len(data) < 2+n {
		return "", "", false
	}
	return string(data[2 : 2+n]), string(data[2+n:]), true
}

// CAA: записи вида "issue letsencrypt.org"; пусто - любой центр может выпустить сертификат.
func CAA(name string) ([]string, error) {
	a, err := Query(name, TypeCAA)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range a.Records {
		u, ok := r.Body.(*dnsmessage.UnknownResource)
		if !ok || r.Header.Type != TypeCAA {
			continue
		}
		if tag, val, ok := ParseCAA(u.Data); ok {
			out = append(out, tag+" "+val)
		}
	}
	return out, nil
}

// Signed: подписана ли зона и проверил ли подпись резолвер.
func Signed(name string) (bool, error) {
	a, err := Query(name, dnsmessage.TypeSOA)
	if err != nil {
		return false, err
	}
	return a.Authentic, nil
}
