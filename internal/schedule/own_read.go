package schedule

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const noStamp = "0000000000000000"

var (
	oneStamp = regexp.MustCompile(`^[0-9a-f]{16}$`)
	unitArgs = regexp.MustCompile(`argv\[\]=(.*?) ; `)
	calendar = regexp.MustCompile(`(?m)^OnCalendar=\*-\*-\* ([0-9]{2}:[0-9]{2}):00$`)
	unitEnv  = regexp.MustCompile(`(?m)^Environment="([A-Z_]+)=((?:[^"\\]|\\.)*)"$`)
	execLine = regexp.MustCompile(`(?m)^ExecStart="((?:[^"\\]|\\.)*)" (.*)$`)

	plistKeys = []string{"Label", "ProgramArguments", "StartCalendarInterval", "EnvironmentVariables", "StandardOutPath", "StandardErrorPath"}
	unitKeys  = []string{"Description", "Type", "Environment", "StandardOutput", "StandardError", "ExecStart", "OnCalendar", "Persistent", "WantedBy"}
)

// written: что записано в файлах задания.
type written struct {
	program, at, stamp string
	env                map[string]string
}

// stampOf: отпечаток файлов, в которых на его месте стоит noStamp.
func stampOf(files [][]byte) string {
	sum := sha256.Sum256(bytes.Join(files, []byte{0}))
	return hex.EncodeToString(sum[:])[:len(noStamp)]
}

// splitArgs: systemd показывает аргументы через пробел, а он бывает и в пути к программе.
func splitArgs(line string, tail int) []string {
	words := strings.Split(line, " ")
	if len(words) <= tail {
		return nil
	}
	cut := len(words) - tail
	return append([]string{strings.Join(words[:cut], " ")}, words[cut:]...)
}

// mine: наше ли это задание. Лишний ключ или чужой отпечаток значат, что его правили руками.
func (o Own) mine(files [][]byte) (written, bool) {
	if slices.ContainsFunc(files, func(b []byte) bool { return b == nil }) {
		return written{}, false
	}
	var w written
	var ok bool
	if runtime.GOOS == "darwin" {
		w, ok = o.minePlist(files[0])
	} else {
		w, ok = o.mineUnits(string(files[0]), string(files[1]))
	}
	if !ok || !oneStamp.MatchString(w.stamp) {
		return written{}, false
	}
	// Меняется только сам аргумент: такие же знаки могут стоять и в пути.
	last, rest := `<string>`+w.stamp+"</string>\n\t</array>", files[0]
	if runtime.GOOS != "darwin" {
		last = ` "` + w.stamp + "\"\n"
	}
	if bytes.Count(rest, []byte(last)) != 1 {
		return written{}, false
	}
	blank := slices.Clone(files)
	blank[0] = bytes.Replace(rest, []byte(last), []byte(strings.Replace(last, w.stamp, noStamp, 1)), 1)
	return w, stampOf(blank) == w.stamp
}

func (o Own) minePlist(data []byte) (written, bool) {
	p, err := readPlist(data)
	if err != nil {
		return written{}, false
	}
	for k := range p {
		if !slices.Contains(plistKeys, k) {
			return written{}, false
		}
	}
	args, _ := p["ProgramArguments"].([]any)
	when, _ := p["StartCalendarInterval"].(map[string]any)
	hour, ok1 := when["Hour"].(int)
	minute, ok2 := when["Minute"].(int)
	if p["Label"] != o.Label || !ok1 || !ok2 || len(when) != 2 || len(args) != len(o.Tail)+2 {
		return written{}, false
	}
	for i, a := range o.Tail {
		if args[i+1] != a {
			return written{}, false
		}
	}
	program, _ := args[0].(string)
	mark, _ := args[len(args)-1].(string)
	env := map[string]string{}
	vars, _ := p["EnvironmentVariables"].(map[string]any)
	for k, v := range vars {
		env[k], _ = v.(string)
	}
	return written{program, fmt.Sprintf("%02d:%02d", hour, minute), mark, env}, filepath.IsAbs(program) && filepath.Base(program) == "tim"
}

func (o Own) mineUnits(service, timer string) (written, bool) {
	for l := range strings.Lines(service + timer) {
		if k, _, pair := strings.Cut(strings.TrimSpace(l), "="); pair && !slices.Contains(unitKeys, k) {
			return written{}, false
		}
	}
	run, when := execLine.FindAllStringSubmatch(service, -1), calendar.FindAllStringSubmatch(timer, -1)
	if len(run) != 1 || len(when) != 1 || !strings.HasPrefix(run[0][2], `"`+strings.Join(o.Tail, `" "`)+`" "`) {
		return written{}, false
	}
	mark := strings.TrimSuffix(strings.TrimPrefix(run[0][2], `"`+strings.Join(o.Tail, `" "`)+`" "`), `"`)
	plain := strings.NewReplacer("%%", "%", `\"`, `"`, `\\`, `\`)
	program, env := strings.ReplaceAll(plain.Replace(run[0][1]), "$$", "$"), map[string]string{}
	for _, m := range unitEnv.FindAllStringSubmatch(service, -1) {
		env[m[1]] = plain.Replace(m[2])
	}
	return written{program, when[0][1], mark, env}, filepath.IsAbs(program) && filepath.Base(program) == "tim"
}

// readPlist: словарь XML-plist; виды значений - только те, что бывают в задании.
func readPlist(data []byte) (map[string]any, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == "dict" {
			v, err := plistValue(d, s)
			out, _ := v.(map[string]any)
			return out, err
		}
	}
}

func plistValue(d *xml.Decoder, s xml.StartElement) (any, error) {
	switch s.Name.Local {
	case "true", "false":
		return s.Name.Local == "true", d.Skip()
	case "string", "key", "integer":
		var text string
		if err := d.DecodeElement(&text, &s); err != nil || s.Name.Local != "integer" {
			return text, err
		}
		return strconv.Atoi(text)
	case "dict", "array":
		dict, list, key := map[string]any{}, []any{}, ""
		for {
			t, err := d.Token()
			if err != nil {
				return nil, errors.Join(err, io.ErrUnexpectedEOF)
			}
			switch t := t.(type) {
			case xml.EndElement:
				if s.Name.Local == "array" {
					return list, nil
				}
				return dict, nil
			case xml.StartElement:
				v, err := plistValue(d, t)
				if err != nil {
					return nil, err
				}
				if t.Name.Local == "key" {
					key = v.(string)
					continue
				}
				if _, twice := dict[key]; twice && s.Name.Local == "dict" {
					return nil, errors.New("ключ записан дважды: " + key)
				}
				dict[key], list = v, append(list, v)
			}
		}
	}
	return nil, errors.New("незнакомое значение " + s.Name.Local)
}
