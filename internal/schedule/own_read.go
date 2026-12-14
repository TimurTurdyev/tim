package schedule

import (
	"bytes"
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

var (
	calendar = regexp.MustCompile(`(?m)^OnCalendar=\*-\*-\* ([0-9]{2}:[0-9]{2}):00$`)
	unitEnv  = regexp.MustCompile(`(?m)^Environment="([A-Z_]+)=((?:[^"\\]|\\.)*)"$`)
	execLine = regexp.MustCompile(`(?m)^ExecStart="((?:[^"\\]|\\.)*)" (.*)$`)

	plistKeys = []string{"Label", "ProgramArguments", "StartCalendarInterval", "EnvironmentVariables", "StandardOutPath", "StandardErrorPath"}
	unitKeys  = []string{"Description", "Type", "Environment", "StandardOutput", "StandardError", "ExecStart", "OnCalendar", "Persistent", "WantedBy"}
)

// mine: наше ли это задание, что оно запускает и во сколько. Лишний ключ значит, что его правили руками.
func (o Own) mine(files [][]byte) (program, at string, env map[string]string, ok bool) {
	if slices.ContainsFunc(files, func(b []byte) bool { return b == nil }) {
		return "", "", nil, false
	}
	if runtime.GOOS == "darwin" {
		return o.minePlist(files[0])
	}
	return o.mineUnits(string(files[0]), string(files[1]))
}

func (o Own) minePlist(data []byte) (program, at string, env map[string]string, ok bool) {
	p, err := readPlist(data)
	if err != nil {
		return "", "", nil, false
	}
	for k := range p {
		if !slices.Contains(plistKeys, k) {
			return "", "", nil, false
		}
	}
	args, _ := p["ProgramArguments"].([]any)
	when, _ := p["StartCalendarInterval"].(map[string]any)
	hour, ok1 := when["Hour"].(int)
	minute, ok2 := when["Minute"].(int)
	if p["Label"] != o.Label || !ok1 || !ok2 || len(when) != 2 || len(args) != len(o.Tail)+1 {
		return "", "", nil, false
	}
	for i, a := range o.Tail {
		if args[i+1] != a {
			return "", "", nil, false
		}
	}
	program, _ = args[0].(string)
	env = map[string]string{}
	vars, _ := p["EnvironmentVariables"].(map[string]any)
	for k, v := range vars {
		env[k], _ = v.(string)
	}
	return program, fmt.Sprintf("%02d:%02d", hour, minute), env, filepath.IsAbs(program) && filepath.Base(program) == "tim"
}

func (o Own) mineUnits(service, timer string) (program, at string, env map[string]string, ok bool) {
	for l := range strings.Lines(service + timer) {
		if k, _, pair := strings.Cut(strings.TrimSpace(l), "="); pair && !slices.Contains(unitKeys, k) {
			return "", "", nil, false
		}
	}
	run, when := execLine.FindAllStringSubmatch(service, -1), calendar.FindAllStringSubmatch(timer, -1)
	if len(run) != 1 || len(when) != 1 || run[0][2] != `"`+strings.Join(o.Tail, `" "`)+`"` {
		return "", "", nil, false
	}
	plain := strings.NewReplacer("%%", "%", `\"`, `"`, `\\`, `\`)
	program, env = strings.ReplaceAll(plain.Replace(run[0][1]), "$$", "$"), map[string]string{}
	for _, m := range unitEnv.FindAllStringSubmatch(service, -1) {
		env[m[1]] = plain.Replace(m[2])
	}
	return program, when[0][1], env, filepath.IsAbs(program) && filepath.Base(program) == "tim"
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
