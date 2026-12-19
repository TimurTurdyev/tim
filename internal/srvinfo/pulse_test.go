package srvinfo

import (
	"errors"
	"testing"
)

func TestParsePulse(t *testing.T) {
	good := "Добро пожаловать\n@@load\n0.00 1.10 0.90 1/200 77\n@@cores\n4\n@@mem\nMemTotal: 8000 kB\nMemAvailable: 0 kB\n@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 1000 600 400 61% /\n@@end\n"
	p, err := pulseOf(good, "", nil)
	if err != nil || !p.HasLoad || p.Load != 0 || p.Cores != 4 || p.MemPct() != 100 || p.DiskPct != 61 || p.DiskSize != 1024000 {
		t.Fatalf("%+v %v", p, err)
	}
	// Невнятное не превращается в ноль и не портит соседей.
	bad := "@@load\nNaN 1 1\n@@cores\n@@mem\nMemTotal: 8000 kB\nMemAvailable: 9000 kB\n@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 1000 600 400 60% /\n@@end\n"
	if p, err = pulseOf(bad, "", nil); err != nil || p.HasLoad || p.HasMem() || p.Cores != 0 || !p.HasDisk() {
		t.Fatalf("%+v %v", p, err)
	}
	if p = ParsePulse("@@load\n-1 0 0\n@@mem\nMemTotal: 8000 kB\n@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 1000 -5 400 60% /\n"); p.HasLoad || p.HasMem() || p.HasDisk() {
		t.Fatalf("%+v", p)
	}
	var tr *Trouble
	if _, err = pulseOf("@@load\n@@cores\n@@mem\n@@df\n@@end\n", "", nil); !errors.As(err, &tr) || !tr.In || tr.Stop {
		t.Fatalf("%v", err)
	}
	if _, err = pulseOf("@@load\n1 1 1\n", "", nil); !errors.As(err, &tr) || tr.In || tr.Stop {
		t.Fatalf("оборванный ответ: %v", err)
	}
	if _, err = pulseOf("", "Permission denied", errors.New("убит сигналом")); !errors.As(err, &tr) || tr.In || !tr.Stop {
		t.Fatalf("не запустился: %v", err)
	}
}
