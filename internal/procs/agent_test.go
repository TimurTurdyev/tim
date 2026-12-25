package procs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Регрессия: сессия, начатая слэш-командой, называлась текстом скилла "Base directory for this skill".
const transcript = `{"type":"user","isMeta":true,"message":{"content":"<local-command-caveat>The command below was run directly</local-command-caveat>"}}
{"type":"user","message":{"content":"<command-name>/clear</command-name>\n<command-message>clear</command-message>\n<command-args></command-args>"}}
{"type":"user","message":{"content":"<command-message>release-notes</command-message>\n<command-name>/release-notes</command-name>\n<command-args>делаем   план</command-args>"}}
{"type":"user","isMeta":true,"message":{"content":[{"type":"text","text":"Base directory for this skill: /x"}]}}
{"type":"user","message":{"content":"потом обычная просьба"}}`

func TestFirstPrompt(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(file, []byte(transcript), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := firstPrompt(file); got != "/release-notes делаем план" {
		t.Fatalf("имя сессии: %q", got)
	}
	ide := []byte(`[{"type":"text","text":"<ide_selection>код</ide_selection>"},{"type":"text","text":"почини\n кнопку"}]`)
	if got := promptText(ide); got != "почини кнопку" {
		t.Fatalf("просьба после вставки IDE: %q", got)
	}
}

// Codex: первыми в журнале идут правила проекта и описание среды, просьба - после них.
func TestFirstPromptCodex(t *testing.T) {
	file := filepath.Join(t.TempDir(), "rollout-x.jsonl")
	text := `{"type":"session_meta","payload":{"id":"1"}}
{"type":"response_item","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"права"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"# AGENTS.md instructions for /x"},{"type":"input_text","text":"<environment_context>"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"проверь корзину"}]}}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := firstPrompt(file); got != "проверь корзину" {
		t.Fatalf("имя сессии Codex: %q", got)
	}
}

// Чужим считается только явно чужое: ошибка в одну сторону гасит чужую работу, в другую - мешает убирать за собой.
func TestClaim(t *testing.T) {
	one := marks{sessions: []string{"A"}, pid: "100", line: []string{"110", "100", "50"}}
	codex := marks{sessions: []string{"B", "A"}, line: []string{"220", "200", "100", "50"}} // его позвала сессия A
	plain := marks{pid: "300", line: []string{"300"}}
	for name, c := range map[string]struct {
		me, it marks
		want   Claim
	}{
		"та же сессия":                     {one, marks{sessions: []string{"A"}, pid: "100"}, Mine},
		"та же сессия, агент перезапущен":  {one, marks{sessions: []string{"A"}, pid: "90", closed: true}, Mine},
		"после /clear номер другой":        {one, marks{sessions: []string{"Z"}, pid: "100"}, Mine},
		"поднял свой помощник":             {one, codex, Mine},
		"меток нет, но выше свой агент":    {one, marks{line: []string{"130", "100"}}, Mine},
		"другая сессия работает":           {one, marks{sessions: []string{"C"}, pid: "400"}, Theirs},
		"другая сессия закрыта":            {one, marks{sessions: []string{"C"}, pid: "400", closed: true}, Closed},
		"меток нет, выше чужой агент":      {one, marks{pid: "300", line: []string{"310", "300"}}, Theirs},
		"меток нет нигде":                  {one, marks{line: []string{"60"}}, Unknown},
		"сам агент":                        {one, marks{pid: "100"}, Self},
		"помощник не гасит хозяина":        {codex, marks{sessions: []string{"A"}, pid: "100"}, Theirs},
		"две сессии Codex одного хозяина":  {codex, marks{sessions: []string{"D", "A"}}, Theirs},
		"Codex больше не работает":         {codex, marks{sessions: []string{"D"}, closed: true}, Closed},
		"общий процесс Codex без сессии":   {codex, marks{pid: "200", line: []string{"200"}}, Unknown},
		"агент без номера сессии, свое":    {plain, marks{pid: "300", line: []string{"310", "300"}}, Mine},
		"агент без номера сессии, не свое": {plain, marks{sessions: []string{"A"}, pid: "100"}, Theirs},
	} {
		pid := "999"
		if c.want == Self {
			pid = "100"
		}
		if got := claim(c.me, c.it, pid); got != c.want {
			t.Errorf("%s: %d, жду %d", name, got, c.want)
		}
	}
}

// Программа агента меток не носит, их носят ее дети. Скрытое окружение - не то же, что окружение без меток.
func TestAgentPrograms(t *testing.T) {
	mark := map[string]string{"CLAUDECODE": "1"}
	l := &lineage{
		parent: map[string]string{"10": "5", "11": "10", "12": "11", "20": "1", "30": "5", "31": "30", "40": "5"},
		name:   map[string]string{"5": "zsh", "10": "agent", "11": "node", "12": "node", "20": "node", "30": "zsh", "31": "node", "40": "codex"},
		env:    map[string]map[string]string{"1": {}, "5": {}, "10": {}, "11": mark, "12": mark, "20": mark, "31": mark, "40": {}},
	}
	var got []string
	for pid, yes := range l.programs() {
		if yes {
			got = append(got, pid)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"10", "40"}) {
		t.Errorf("программы агентов: %v", got)
	}
}

// Сессия codex своего процесса не называет: пока старше сервера работает хоть один codex, она может быть жива.
func TestCodexGone(t *testing.T) {
	l := &lineage{
		parent: map[string]string{"10": "5", "20": "1"},
		name:   map[string]string{"10": "codex", "20": "node"},
		age:    map[string]time.Duration{"10": 30 * time.Hour, "20": 20 * time.Hour},
		env:    map[string]map[string]string{"20": {"CODEX_THREAD_ID": "D"}},
		agents: map[string]bool{"10": true},
	}
	if m := l.read("20"); m.closed {
		t.Error("codex старше сервера работает, а сессия названа закрытой")
	}
	if l.age["10"] = time.Hour; !l.read("20").closed {
		t.Error("codex запущен позже сервера, а сессия названа работающей")
	}
	if !l.shelters("5") || l.shelters("20") {
		t.Error("в 5 работает агент, в 20 - нет")
	}
}
