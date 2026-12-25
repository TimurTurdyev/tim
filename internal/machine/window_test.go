package machine

import (
	"slices"
	"testing"

	"github.com/TimurTurdyev/tim/internal/procs"
)

func TestStrangersOnPort(t *testing.T) {
	info := map[string]procs.Proc{
		"10": {PID: "10", PPID: "1", Args: "php -S :80"},
		"11": {PID: "11", PPID: "10", Args: "php worker"},
		"12": {PID: "12", PPID: "11", Args: "sh"},
		"13": {PID: "13", PPID: "1", Args: "php -S :80"},
		"20": {PID: "20", PPID: "1", Args: "/Applications/Notes"},
	}
	cases := []struct {
		main string
		pids []string
		want []string
	}{
		{"10", []string{"10"}, nil},
		{"10", []string{"12", "11", "10", "13"}, nil},
		{"11", []string{"10", "11"}, nil},
		{"10", []string{"10", "11", "20"}, []string{"20"}},
		{"20", []string{"10", "11", "20"}, []string{"10", "11"}},
		{"10", []string{"10", "99"}, []string{"99"}},
	}
	for _, c := range cases {
		if got := strangers(c.main, c.pids, info); !slices.Equal(got, c.want) {
			t.Errorf("%s среди %v: чужие %v, жду %v", c.main, c.pids, got, c.want)
		}
	}
}

func TestSift(t *testing.T) {
	claims := map[string]procs.Claim{"mine": procs.Mine, "their": procs.Theirs, "old": procs.Closed, "who": procs.Unknown, "self": procs.Self, "term": procs.Shared}
	for _, c := range []struct {
		pids    []string
		foreign bool
		stop    []string
	}{
		{[]string{"mine", "their", "who"}, false, []string{"mine"}},
		{[]string{"their", "who", "old"}, false, []string{"who", "old"}},
		{[]string{"their"}, false, nil},
		{[]string{"term"}, false, nil},
		{[]string{"mine", "their", "self"}, true, []string{"mine", "their"}},
	} {
		stop, left := sift(c.pids, claims, c.foreign)
		if !slices.Equal(stop, c.stop) || len(stop)+len(left) != len(c.pids) {
			t.Errorf("%v, foreign %v: остановить %v, оставить %v", c.pids, c.foreign, stop, left)
		}
	}
}
