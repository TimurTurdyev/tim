package baseline

import (
	"testing"
	"time"
)

func items(kind string, keys ...string) []Item {
	var out []Item
	for _, k := range keys {
		out = append(out, Item{Kind: kind, Key: k})
	}
	return out
}

func TestObserve(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t1 := time.Date(2026, 10, 27, 18, 0, 0, 0, time.UTC)
	t2, t3, t4 := t1.Add(15*time.Hour), t1.Add(20*time.Hour), t1.Add(30*time.Hour)

	r := Observe("srv", Snapshot{"key": items("key", "a", "b"), "port": items("port", "22")}, t1)
	if len(r.New) != 0 || r.First["key"] != 2 || r.First["port"] != 1 {
		t.Fatalf("первое наблюдение: %+v", r)
	}
	// Ключи не прочитаны (нет вида в снимке) - они не трогаются; новый порт - новое.
	r = Observe("srv", Snapshot{"port": items("port", "22", "6379")}, t2)
	if len(r.New) != 1 || r.New[0].Key != "6379" || !r.New[0].After.Equal(t1) || !r.New[0].Seen.Equal(t2) {
		t.Fatalf("новый порт: %+v", r.New)
	}
	// Новое держится и на следующем обходе, с прежним временем.
	r = Observe("srv", Snapshot{"port": items("port", "22", "6379"), "key": items("key", "a", "b", "c")}, t3)
	if len(r.New) != 2 || !r.New[0].Seen.Equal(t2) || r.New[1].Key != "c" {
		t.Fatalf("новое держится: %+v", r.New)
	}
	if err := Accept("srv", "key", "c"); err != nil {
		t.Fatal(err)
	}
	// Отмеченное своим не возвращается; пропавший порт уходит из нового, закрытый своё не забывает.
	r = Observe("srv", Snapshot{"port": items("port"), "key": items("key", "a", "b", "c")}, t4)
	if len(r.New) != 0 {
		t.Fatalf("после отметки и пропажи: %+v", r.New)
	}
	r = Observe("srv", Snapshot{"port": items("port", "22")}, t4.Add(time.Hour))
	if len(r.New) != 0 {
		t.Fatalf("снова открытый свой порт: %+v", r.New)
	}
}

func TestPrev(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	now := time.Now()
	Observe("dom", Snapshot{"MX": items("MX", "mx.yandex.net")}, now)
	r := Observe("dom", Snapshot{"MX": items("MX", "mx.relay.example")}, now.Add(time.Hour))
	if len(r.New) != 1 || r.New[0].Prev != "mx.yandex.net" {
		t.Fatalf("было: %+v", r.New)
	}
}

// Пока вид не читали, время его прошлого наблюдения стоит: иначе найденное потом получило бы ложное "появилось после".
func TestUnread(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t1 := time.Date(2026, 10, 27, 18, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return t1.Add(time.Duration(h) * time.Hour) }
	Observe("dom", Snapshot{"A": items("A", "192.0.2.1"), "ct": items("ct", "1")}, t1)
	for _, h := range []int{5, 10} {
		if r := ObserveAt("dom", Snapshot{"A": items("A", "192.0.2.1")}, at(h), map[string]time.Time{"ct": {}, "ct-issuer": {}}); len(r.New) != 0 {
			t.Fatalf("непрочитанное стало новым: %+v", r.New)
		}
	}
	r := Observe("dom", Snapshot{"A": items("A", "192.0.2.2"), "ct": items("ct", "1", "2")}, at(20))
	if len(r.New) != 2 {
		t.Fatalf("%+v", r.New)
	}
	for _, it := range r.New {
		if want := map[string]time.Time{"A": at(10), "ct": t1}[it.Kind]; !it.After.Equal(want) || !it.Seen.Equal(at(20)) {
			t.Errorf("%s: после %v, жду %v", it.Kind, it.After, want)
		}
	}
	// Найденное новым остается и без чтения, а после чтения счет снова общий.
	if r = ObserveAt("dom", Snapshot{"A": items("A", "192.0.2.2")}, at(21), map[string]time.Time{"ct": {}}); len(r.New) != 2 {
		t.Errorf("новый выпуск забыт: %+v", r.New)
	}
	Observe("dom", Snapshot{"ct": items("ct", "1", "2")}, at(22))
	r = Observe("dom", Snapshot{"ct": items("ct", "1", "2", "3")}, at(23))
	if it := r.New[len(r.New)-1]; it.Key != "3" || !it.After.Equal(at(22)) {
		t.Errorf("%+v", it)
	}
}

// Повторное чтение того же кеша не сдвигает время данных, а запоздалый старый ответ не меняет ничего.
func TestReadTime(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t1 := time.Date(2026, 10, 27, 10, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return t1.Add(time.Duration(h) * time.Hour) }
	see := func(now, read int, keys ...string) []Item {
		return ObserveAt("dom", Snapshot{"ct": items("ct", keys...)}, at(now), map[string]time.Time{"ct": at(read)}).New
	}
	Observe("dom", Snapshot{"A": items("A", "192.0.2.1")}, at(1))
	if see(1, 0, "1"); len(load("dom").Known["ct"]) != 1 {
		t.Fatal("первый ответ из кеша не запомнен")
	}
	ObserveAt("dom", Snapshot{}, at(2), map[string]time.Time{"ct": {}})
	see(3, 0, "1")
	got := see(7, 6, "1", "2")
	if len(got) != 1 || !got[0].After.Equal(t1) || !got[0].Seen.Equal(at(7)) {
		t.Fatalf("%+v", got)
	}
	if got = see(8, 5, "1"); len(got) != 1 || got[0].Key != "2" {
		t.Errorf("старый ответ убрал новое: %+v", got)
	}
	if got = see(9, 9, "1", "2", "3"); len(got) != 2 || !got[1].After.Equal(at(6)) {
		t.Errorf("%+v", got)
	}
}
