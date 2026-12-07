package main

import (
	"bufio"
	"os"
	"os/exec"
	"testing"
)

const (
	rareKey  = 80     // F19: на обычной клавиатуре ее нет
	rareMods = 0x1b00 // Ctrl, Option, Cmd и Shift
)

// Настоящая macOS, но клавиша, которую не нажать случайно: занять, увидеть чужую занятость, отпустить.
func TestClaimKey(t *testing.T) {
	if os.Getenv("TIM_HOLD_KEY") != "" {
		free, err := claim(rareKey, rareMods)
		if err != nil {
			os.Exit(3)
		}
		_, _ = os.Stdout.WriteString("держу\n")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		if free() != nil {
			os.Exit(4)
		}
		os.Exit(0)
	}
	free, err := claim(rareKey, rareMods)
	if err != nil {
		t.Skip("сочетание не дали занять: ", err)
	}
	if err := free(); err != nil {
		t.Fatal(err)
	}
	other := exec.Command(os.Args[0], "-test.run=^TestClaimKey$")
	other.Env = append(os.Environ(), "TIM_HOLD_KEY=1")
	in, err1 := other.StdinPipe()
	out, err2 := other.StdoutPipe()
	if err1 != nil || err2 != nil || other.Start() != nil {
		t.Fatal("второй процесс не запустился")
	}
	if line, _ := bufio.NewReader(out).ReadString('\n'); line != "держу\n" {
		t.Fatalf("второй процесс: %q", line)
	}
	if free, err := claim(rareKey, rareMods); err == nil {
		_ = free()
		t.Error("чужая занятость не видна")
	}
	_, _ = in.Write([]byte("\n"))
	if err := other.Wait(); err != nil {
		t.Fatal(err)
	}
	free, err = claim(rareKey, rareMods)
	if err != nil {
		t.Fatal("после освобождения все еще занято: ", err)
	}
	if err := free(); err != nil {
		t.Fatal(err)
	}
}
