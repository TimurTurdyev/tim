package report

import (
	"bytes"
	"reflect"
	"testing"
	"time"
)

func TestEncodeDecode(t *testing.T) {
	want := []Block{
		Heading("Раздел"),
		Facts{{Key: "место", Value: "92%", Level: Warn}, {Key: "имя", Value: "x"}},
		Table{Columns: []Column{{Title: "ИМЯ", Style: Key}, {Title: "ВЕС", Kind: Bytes, Style: Muted}, {Title: "ВОЗРАСТ", Kind: Duration}, {Title: "ШТУК", Kind: Number}},
			Rows: [][]any{{"а", int64(5 << 30), 90 * time.Second, int64(3)}, {Mark{Text: "б", Level: Bad}, int64(0), time.Duration(0), int64(0)}}},
		Findings{{Area: "диск", Level: Bad, Text: "кончается", Why: "мало", Fix: "tim disk", Subject: "x"}},
		Note("мелко"),
		Next{{Text: "дальше", Command: "tim top"}},
	}
	raw, err := Encode(Report{Title: "Отчет", Verdict: Verdict{Level: Warn, Text: "так себе"}, Blocks: want})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Отчет" || got.Verdict != (Verdict{Level: Warn, Text: "так себе"}) {
		t.Errorf("шапка: %q %+v", got.Title, got.Verdict)
	}
	if !reflect.DeepEqual(got.Blocks, want) {
		t.Errorf("блоки\n%#v\nжду\n%#v", got.Blocks, want)
	}
}
