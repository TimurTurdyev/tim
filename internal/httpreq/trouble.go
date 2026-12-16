package httpreq

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// explainError называет причину своими словами: в тексте net/http бывает адрес с параметрами и имя прокси с паролем.
func (r *Ready) explainError(ctx context.Context, err error, connected bool) *Failure {
	kind, text := "", ""
	say := func(k, t string) { kind, text = k, t }
	raw := err.Error()
	op, _ := errors.AsType[*net.OpError](err)
	dns, _ := errors.AsType[*net.DNSError](err)
	header, _ := errors.AsType[tls.RecordHeaderError](err)
	switch {
	case errors.Is(context.Cause(ctx), errLate) && !connected:
		say("timeout", "Соединения нет за "+seconds(r.limit))
	case errors.Is(context.Cause(ctx), errLate):
		say("timeout", "Ответа нет за "+seconds(r.limit))
	case ctx.Err() != nil:
		say("stopped", "Остановлено")
	case r.proxy != nil && !connected && !isTLS(err):
		say("proxy", "Прокси "+r.proxy.Host+" не дал соединиться")
	case dns != nil:
		say("dns", "Имя "+r.addr.host+" не нашлось в DNS")
	case isTLS(err):
		say("tls", tlsText(err))
	case header.Msg != "" || strings.Contains(raw, "server gave HTTP response to HTTPS client"):
		say("tls", "На этом порту отвечают без TLS: попробуй http://")
	case errors.Is(err, syscall.ECONNREFUSED):
		say("refused", "На "+r.addr.hostPort(true)+" никто не отвечает: соединение отклонено")
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTDOWN):
		say("network", "До "+r.addr.host+" нет пути по сети")
	case strings.Contains(raw, "response headers exceeded"):
		say("protocol", "Заголовки ответа больше 256 КБ")
	case strings.Contains(raw, "malformed HTTP"), strings.Contains(raw, "malformed MIME"):
		say("protocol", "Ответ не похож на HTTP")
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		say("closed", "Сервер закрыл соединение без ответа")
	case op != nil && op.Op == "dial":
		say("network", "Соединиться с "+r.addr.hostPort(true)+" не вышло")
	default:
		say("closed", "Соединение прервалось до ответа")
	}
	return &Failure{Kind: kind, Text: text}
}

func seconds(d time.Duration) string {
	if d%time.Minute == 0 {
		return strconv.Itoa(int(d.Minutes())) + " мин"
	}
	return strconv.Itoa(int(d.Seconds())) + " с"
}

func isTLS(err error) bool {
	_, verify := errors.AsType[*tls.CertificateVerificationError](err)
	_, alert := errors.AsType[tls.AlertError](err)
	return verify || alert || strings.Contains(err.Error(), "tls: ") && !strings.Contains(err.Error(), "first record does not look like")
}

func tlsText(err error) string {
	host, badHost := errors.AsType[x509.HostnameError](err)
	invalid, bad := errors.AsType[x509.CertificateInvalidError](err)
	_, verify := errors.AsType[*tls.CertificateVerificationError](err)
	switch {
	case badHost && host.Certificate != nil:
		return "Сертификат выдан другому имени"
	case bad && invalid.Reason == x509.Expired:
		return "Сертификат просрочен или еще не начал действовать"
	case verify:
		return "Сертификату нельзя доверять: его издателя нет среди доверенных. Проверку tim не отключает"
	}
	return "Защищенное соединение не установилось"
}
