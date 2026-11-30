// mascot показывает все фазы Слэша: настроения, моргание, уши и ответ на успех и ошибку по кадрам.
// Запуск: go run ./tools/mascot [-light].
package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/TimurTurdyev/tim/internal/brand"
)

func main() {
	light := flag.Bool("light", false, "цвета светлой темы")
	flag.Parse()
	row := func(title string, moods ...brand.Mood) {
		fmt.Println("\n  " + title)
		lines := make([]string, brand.MascotCompactHeight)
		for _, m := range moods {
			for i, l := range brand.MascotCompact(brand.Look{Mood: m, Light: *light}, brand.TrueColor) {
				lines[i] += "    " + l
			}
		}
		fmt.Println(strings.Join(lines, "\n"))
	}
	for _, m := range []struct {
		name string
		mood brand.Mood
	}{{"спокоен", brand.Calm}, {"рад", brand.Happy}, {"встревожен", brand.Worried}, {"расстроен", brand.Upset}, {"спит", brand.Asleep}} {
		row(m.name+": обычно, моргнул, услышал", m.mood, m.mood|brand.Blink, m.mood|brand.Perk)
	}
	answer := func(title string, m brand.Mood) {
		row(title+": четыре кадра по 250 мс, дальше держится настроение; последний - через 6 с, если машина была спокойна", m|brand.Perk, m, m|brand.Perk, m, brand.Calm)
	}
	answer("успех", brand.Happy)
	answer("ошибка", brand.Upset)
}
