package runner

import (
	"bufio"
	"io"
	"os"
	"strings"
)

var stdin = bufio.NewReader(os.Stdin)

func fmtScan(dst *string) (int, error) {
	// Вместо ввода агент дает сокет: ответа в нем не будет, но и конца тоже - ждали бы вечно.
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeSocket != 0 {
		return 0, io.EOF
	}
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return 0, err
	}
	*dst = strings.TrimSpace(line)
	return 1, nil
}
