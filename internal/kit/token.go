package kit

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/TimurTurdyev/tim/internal/conv"
)

const (
	sampleSecret = "primer-sekreta-dlya-proverki-hs256"
	stamp        = "2006-01-02 15:04:05 MST"
)

// rawClaims: содержимое токена ровно таким, как его написали.
type rawClaims struct {
	jwt.MapClaims
	raw json.RawMessage
}

func (c rawClaims) MarshalJSON() ([]byte, error) { return c.raw, nil }

func handleJWT(_ context.Context, q Request) (Result, error) {
	if q.Opt["mode"] == "make" {
		return makeJWT(q)
	}
	token := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q.Text), "Bearer "))
	j, err := conv.DecodeJWT(token)
	if err != nil {
		return Result{}, errors.New("токен не разобрать: в JWT три части через точку, первые две - JSON в Base64")
	}
	head, _, err := parseJSON(string(j.Header))
	if err != nil {
		return Result{}, errors.New("заголовок токена не разобрать")
	}
	body, p, err := parseJSON(string(j.Claims))
	if err != nil {
		return Result{}, errors.New("содержимое токена не разобрать")
	}
	r := Result{Text: "{\n  \"header\": " + strings.ReplaceAll(head.text("  "), "\n", "\n  ") + ",\n  \"payload\": " + strings.ReplaceAll(body.text("  "), "\n", "\n  ") + "\n}",
		Notes: append(checkJWT(q, token), twins(p)...), File: &File{Name: "token.json"}}
	names := map[string]string{"iat": "Выпущен", "nbf": "Действует с", "exp": "Действует до"}
	for _, k := range []string{"iat", "nbf", "exp"} {
		if t, ok := j.Times[k]; ok {
			f := Fact{Key: names[k], Value: t.Local().Format(stamp) + ", " + ago(t)}
			if k == "exp" && time.Now().After(t) || k == "nbf" && time.Now().Before(t) {
				f.Level = "bad"
			}
			r.Facts = append(r.Facts, f)
		}
	}
	return r, nil
}

// checkJWT говорит о подписи отдельно от содержимого: прочитать токен можно и без нее.
func checkJWT(q Request, token string) []Note {
	var head struct {
		Alg string `json:"alg"`
	}
	b, _ := conv.Base64Decode(strings.Split(token, ".")[0])
	_ = json.Unmarshal(b, &head)
	isNone := strings.EqualFold(head.Alg, "none")
	if jwt.GetSigningMethod(head.Alg) == nil {
		head.Alg = "неизвестный алгоритм"
	}
	if isNone || strings.HasSuffix(token, ".") {
		return []Note{note("bad", "Подписи нет: такой токен мог составить кто угодно")}
	}
	if strings.TrimSpace(q.More) == "" {
		return []Note{{Level: "warn", Text: fmt.Sprintf("Подпись не проверена (%s): токен только прочитан. Чтобы проверить, впиши ключ", head.Alg),
			Bare: "Подпись не проверена: токен только прочитан"}}
	}
	key, err := jwtKey(q, head.Alg, false)
	if err != nil {
		return []Note{note("bad", "Подпись не проверена: %s", err)}
	}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{head.Alg}), jwt.WithoutClaimsValidation())
	if _, err := parser.Parse(token, func(*jwt.Token) (any, error) { return key, nil }); err != nil {
		return []Note{note("bad", "Подпись не сходится (%s): ключ другой или токен изменен", head.Alg)}
	}
	return []Note{note("ok", "Подпись верна (%s)", head.Alg)}
}

// jwtKey выбирает вид ключа по алгоритму: открытый ключ секретом HMAC не считается.
func jwtKey(q Request, alg string, private bool) (any, error) {
	text := q.More
	isPEM := strings.Contains(text, "-----BEGIN")
	b := []byte(text)
	var key any
	var err error
	switch {
	case strings.HasPrefix(alg, "HS"):
		if isPEM {
			return nil, errors.New("для " + alg + " нужен секрет, а здесь PEM")
		}
		if q.on("b64") {
			if b, err = conv.Base64Decode(text); err != nil {
				return nil, errors.New("секрет не в Base64")
			}
		} else {
			b = []byte(strings.TrimRight(text, "\r\n"))
		}
		return b, nil
	case !isPEM:
		return nil, errors.New("для " + alg + " нужен ключ в виде PEM")
	case strings.HasPrefix(alg, "RS"), strings.HasPrefix(alg, "PS"):
		if private {
			key, err = jwt.ParseRSAPrivateKeyFromPEM(b)
		} else {
			key, err = jwt.ParseRSAPublicKeyFromPEM(b)
		}
	case strings.HasPrefix(alg, "ES"):
		if private {
			key, err = jwt.ParseECPrivateKeyFromPEM(b)
		} else {
			key, err = jwt.ParseECPublicKeyFromPEM(b)
		}
	case alg == "EdDSA":
		if private {
			key, err = jwt.ParseEdPrivateKeyFromPEM(b)
		} else {
			key, err = jwt.ParseEdPublicKeyFromPEM(b)
		}
	default:
		return nil, errors.New("такой алгоритм не поддержан")
	}
	if err != nil {
		what := "открытый"
		if private {
			what = "закрытый"
		}
		return nil, errors.New("для " + alg + " нужен " + what + " ключ этого вида в PEM")
	}
	return key, nil
}

func makeJWT(q Request) (Result, error) {
	v, p, err := parseJSON(q.Text)
	if err != nil {
		return Result{}, err
	}
	if v.kind != '{' {
		return Result{}, at(q.Text, v.at, "содержимое токена - объект JSON")
	}
	alg := q.Opt["alg"]
	if alg == "" {
		alg = "HS256"
	}
	method := jwt.GetSigningMethod(alg)
	if method == nil || alg == "none" {
		return Result{}, errors.New("такого алгоритма нет")
	}
	if strings.TrimSpace(q.More) == "" {
		return Result{}, &Fault{Text: "нужен ключ подписи", Offset: -1, More: true}
	}
	key, err := jwtKey(q, alg, true)
	if err != nil {
		return Result{}, &Fault{Text: err.Error(), Offset: -1, More: true}
	}
	s, err := jwt.NewWithClaims(method, rawClaims{raw: json.RawMessage(v.text(""))}).SignedString(key)
	if err != nil {
		return Result{}, &Fault{Text: "этим ключом подписать не вышло: проверь его вид и длину", Offset: -1, More: true}
	}
	r := Result{Text: s, Notes: twins(p), File: &File{Name: "token.txt"}}
	if b, ok := key.([]byte); ok && len(b) < 32 {
		r.Notes = append(r.Notes, note("warn", "Секрет короче 32 байт: для настоящего токена этого мало"))
	}
	return r, nil
}

func readCertificate(_ context.Context, q Request) (Result, error) {
	in := q.File
	if in == nil {
		in = []byte(q.Text)
	}
	var certs []*x509.Certificate
	var notes []Note
	bad := errors.New("сертификат поврежден или записан не полностью")
	if strings.Contains(string(in), "-----BEGIN") {
		hidden := false
		for rest := in; ; {
			var b *pem.Block
			if b, rest = pem.Decode(rest); b == nil {
				break
			}
			switch {
			case strings.HasSuffix(b.Type, "CERTIFICATE"):
				c, err := x509.ParseCertificate(b.Bytes)
				if err != nil {
					return Result{}, bad
				}
				certs = append(certs, c)
			case strings.HasSuffix(b.Type, "PRIVATE KEY"):
				hidden = true
			}
		}
		if hidden {
			notes = append(notes, note("warn", "Рядом лежит закрытый ключ: он не читается и не показывается"))
		}
		if len(certs) == 0 {
			return Result{Notes: notes}, errors.New("в тексте нет целого блока CERTIFICATE")
		}
	} else {
		c, err := x509.ParseCertificate(in)
		if err != nil {
			return Result{}, errors.New("это не сертификат: нужен PEM с BEGIN CERTIFICATE или файл DER")
		}
		certs = append(certs, c)
	}
	r := Result{Notes: notes}
	now := time.Now()
	for i, c := range certs {
		group := ""
		if len(certs) > 1 {
			group = fmt.Sprintf("Сертификат %d из %d", i+1, len(certs))
		}
		add := func(k, v, level string) {
			if v != "" {
				r.Facts = append(r.Facts, Fact{Key: k, Value: v, Level: level, Group: group})
			}
		}
		add("Кому", c.Subject.String(), "")
		add("Кем выдан", c.Issuer.String(), "")
		names := append([]string{}, c.DNSNames...)
		for _, ip := range c.IPAddresses {
			names = append(names, ip.String())
		}
		names = append(names, c.EmailAddresses...)
		add("Имена", strings.Join(names, ", "), "")
		level := func(late bool) string {
			if late {
				return "bad"
			}
			return ""
		}
		add("Действует с", c.NotBefore.Local().Format(stamp), level(now.Before(c.NotBefore)))
		add("Действует до", c.NotAfter.Local().Format(stamp)+", "+ago(c.NotAfter), level(now.After(c.NotAfter)))
		add("Ключ", keyName(c), "")
		add("Подпись", c.SignatureAlgorithm.String(), "")
		if c.IsCA {
			add("Роль", "удостоверяющий центр", "")
		}
		add("Номер", hex.EncodeToString(c.SerialNumber.Bytes()), "")
		one, two := sha1.Sum(c.Raw), sha256.Sum256(c.Raw)
		add("SHA1", hex.EncodeToString(one[:]), "")
		add("SHA256", hex.EncodeToString(two[:]), "")
		if i+1 < len(certs) && c.CheckSignatureFrom(certs[i+1]) != nil {
			r.Notes = append(r.Notes, note("bad", "Сертификат %d не подписан следующим: цепочка собрана не по порядку", i+1))
		}
	}
	r.Notes = append(r.Notes, note("info", "Доверие и отзыв не проверялись: для этого нужна сеть"))
	return r, nil
}

func keyName(c *x509.Certificate) string {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA, %d бит", k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA, " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return c.PublicKeyAlgorithm.String()
}

func sumHash(ctx context.Context, q Request) (Result, error) {
	in := q.File
	if in == nil {
		in = []byte(q.Text)
	}
	kinds := []struct {
		name string
		make func() hash.Hash
	}{{"MD5", md5.New}, {"SHA1", sha1.New}, {"SHA256", sha256.New}, {"SHA512", sha512.New}}
	var r Result
	want, match := strings.ToLower(strings.Join(strings.Fields(q.Opt["want"]), "")), ""
	add := func(name, sum string) {
		f := Fact{Key: name, Value: sum}
		if want != "" && want == sum {
			f.Level, match = "ok", name
		}
		r.Facts = append(r.Facts, f)
	}
	only := strings.ToUpper(q.Opt["algo"]) // пусто или ALL - все суммы
	picked := func(name string) bool { return only == "" || only == "ALL" || only == name }
	for _, k := range kinds {
		if !picked(k.name) {
			continue
		}
		h, name := k.make(), k.name
		if key := q.Opt["key"]; key != "" {
			h, name = hmac.New(k.make, []byte(key)), "HMAC-"+k.name
		}
		h.Write(in)
		add(name, hex.EncodeToString(h.Sum(nil)))
		if ctx.Err() != nil {
			return Result{}, stopped(ctx)
		}
	}
	if q.Opt["key"] == "" && picked("CRC32") {
		add("CRC32", fmt.Sprintf("%08x", crc32.ChecksumIEEE(in)))
	}
	if len(r.Facts) == 0 {
		return Result{}, errors.New("CRC32 с ключом не считается")
	}
	switch {
	case want == "":
	case match != "":
		r.Notes = append(r.Notes, note("ok", "Сумма сходится: %s", match))
	default:
		r.Notes = append(r.Notes, note("bad", "Сумма не сходится ни с одной из посчитанных"))
	}
	if q.File == nil && strings.HasSuffix(q.Text, "\n") {
		r.Notes = append(r.Notes, note("info", "В конце текста перенос строки, он тоже посчитан"))
	}
	return r, nil
}

func makePasswords(_ context.Context, q Request) (Result, error) {
	n := q.num("n", 5, 1, 100)
	list := make([]string, n)
	var bits float64
	for i := range list {
		if q.Opt["kind"] == "human" {
			list[i], bits = conv.HumanPassword(q.num("words", 4, 2, 8), "-")
			continue
		}
		size, set := q.num("size", 20, 8, 128), 62
		if q.on("symbols") {
			set += 22
		}
		if q.on("clear") {
			set -= 6
		}
		s, err := conv.Password(size, q.on("symbols"), q.on("clear"))
		if err != nil {
			return Result{}, err
		}
		list[i], bits = s, float64(size)*math.Log2(float64(set))
	}
	f := Fact{Key: "Стойкость", Value: fmt.Sprintf("около %.0f бит", math.Floor(bits)), Level: "ok"}
	if bits < 60 {
		f.Value, f.Level = f.Value+": мало для важного", "warn"
	}
	return Result{Text: strings.Join(list, "\n"), Facts: []Fact{f}}, nil
}

func makeUUIDs(_ context.Context, q Request) (Result, error) {
	list := make([]string, q.num("n", 5, 1, 1000))
	for i := range list {
		s := conv.UUIDv4()
		if q.Opt["v"] == "7" {
			s = conv.UUIDv7(time.Now())
		}
		if q.on("plain") {
			s = strings.ReplaceAll(s, "-", "")
		}
		if q.on("upper") {
			s = strings.ToUpper(s)
		}
		list[i] = s
	}
	return Result{Text: strings.Join(list, "\n"), File: &File{Name: "uuid.txt"}}, nil
}

// Sample собирает пример, который нельзя написать заранее: со сроком и подписью.
func Sample(tool string) (string, error) {
	now := time.Now()
	if tool == "jwt" {
		return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "demo", "name": "Анна", "role": "editor", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}).SignedString([]byte(sampleSecret))
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(20261223), Subject: pkix.Name{CommonName: "shop.example.com", Organization: []string{"Example"}}, DNSNames: []string{"shop.example.com", "www.example.com"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(89 * 24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), nil
}
