package brand

import (
	"fmt"
	"strings"
)

const (
	MascotCompactWidth  = 14
	MascotCompactHeight = 5
)

const (
	Calm Mood = iota
	Happy
	Upset
	Asleep
	Worried

	Blink Mood = 1 << 4
	Perk  Mood = 1 << 5 // уши дрогнули: Слэш услышал
)

// Слэш: две косые черты вместо ушей, точка оставляет фон терминала.
var mascotPoses = [...]mascotPose{
	Calm: {
		dark: RGB{69, 223, 190}, light: RGB{0, 130, 109},
		rows: [2 * MascotCompactHeight]string{
			".............MMMM....MMMM...",
			"...........MMMM....MMMM.....",
			".........MMMM....MMMM.......",
			".......MMMM....MMMM.........",
			"......MMMMMMMMMMMMMMMM......",
			".....MMMMMM...MMMM...MMM....",
			".MMMM.MMMMM...MMMM...MMM....",
			".MMMMMMMMMMMMMMMMMMMMMMMM...",
			".....MMMMMMMMMMMMMMMMMMM....",
			".......MMMMMM.....MMMMMMM...",
		},
	},
	Happy: {
		dark: RGB{103, 228, 165}, light: RGB{8, 120, 73},
		rows: [2 * MascotCompactHeight]string{
			".............MMMM....MMMM...",
			"..........MMMMM...MMMMM.....",
			".......MMMMM...MMMMM........",
			"......MMMMMMMMMMMMMMMM......",
			".....MMMM....MMMM....MMM....",
			"MMMM.MMM..MM..MM..MM..MMM...",
			"MMMMMMMMMMMMMMMMMMMMMMMMM...",
			".....MMMMMMMMMMMMMMMMMM.....",
			"...MMMMMMMMM.......MMMMMMMM.",
			"............................",
		},
	},
	Worried: {
		dark: RGB{255, 191, 89}, light: RGB{153, 89, 0},
		rows: [2 * MascotCompactHeight]string{
			".......MMMM.....MMMM........",
			".......MMMM.....MMMM........",
			".......MMMM.....MMMM........",
			".......MMMM.....MMMM........",
			"......MMMMMMMMMMMMMMMM......",
			".....MMMMM....MMM....MMM....",
			".MMMM.MMMM....MMM....MMM....",
			".MMMMMMMMM....MMM....MMM....",
			".....MMMMMMMMMMMMMMMMMMM....",
			"......MMMMMMMM...MMMMMMMM...",
		},
	},
	Upset: {
		dark: RGB{255, 116, 122}, light: RGB{196, 46, 57},
		rows: [2 * MascotCompactHeight]string{
			"............................",
			"MMMMMMMMMMM.................",
			".......MMMMMMMMMMMMM........",
			"MMMMMMMMMMMMMMMMMMMMMMMM....",
			"......MMMMMMMMMMMMMMMMMMMM..",
			".MMMM.MMM...MMMMMMMMM...MM..",
			".MMMMMMMMMM...MMMMM...MMMM..",
			".....MMMMMMMMMMMMMMMMMMMM...",
			"......MMMMMMMMMMMMMMMMMM....",
			"......MMMMMMMM...MMMMMMMM...",
		},
	},
	Asleep: {
		dark: RGB{112, 145, 173}, light: RGB{82, 107, 136},
		rows: [2 * MascotCompactHeight]string{
			".....................MMMMMM.",
			"........................MM..",
			"......................MM....",
			"...MMMMMMMMM..MMMM...MMMMMM.",
			".MMMMM...MMMMMMMMMMM........",
			".MMM..MMMMMMMMMMMMMMMMMM....",
			".MMM.MMMMMMMMMMMMMMMMMMMM...",
			".MMMMMMMMM.....MMM.....MM...",
			".....MMMMMMMMMMMMMMMMMMMMM..",
			"......MMMMMMMMMMMMMMMMMMM...",
		},
	},
}

// perkEars: верхние пиксели позы, пока уши подняты; голова и тело на месте.
var perkEars = [len(mascotPoses)][]string{
	Calm: {
		".......MMMM.....MMMM........",
		".......MMMM.....MMMM........",
		".......MMMM.....MMMM........",
		".......MMMM.....MMMM........",
	},
	Happy: {
		".......MMMM.....MMMM........",
		".......MMMM.....MMMM........",
		".......MMMM.....MMMM........",
	},
	Worried: {
		"...MMMM.............MMMM....",
		".....MMMM.........MMMM......",
		"......MMMM.......MMMM.......",
		".......MMMM.....MMMM........",
	},
	Upset: {
		"..MMMMMMMM..................",
		".......MMMMMMMMMM...........",
		"..MMMMMMM...MMMMMMMMM.......",
	},
	Asleep: {
		"......MMM............MMMMMM.",
		".....MMMM...............MM..",
		"....MMMM..............MM....",
		"...MMMMMM.....MMMM...MMMMMM.",
	},
}

// Биты четвертинки от старшего к младшему: слева направо, сверху вниз.
const quads = " \u2597\u2596\u2584\u259d\u2590\u259e\u259f\u2598\u259a\u258c\u2599\u2580\u259c\u259b\u2588"

type Mood int

type Look struct {
	Mood  Mood
	Light bool
}

type mascotPose struct {
	dark, light RGB
	rows        [2 * MascotCompactHeight]string
}

// poseOf: пиксели позы вместе с морганием и поднятыми ушами.
func poseOf(m Mood) mascotPose {
	mood := m &^ (Blink | Perk)
	if mood < Calm || mood >= Mood(len(mascotPoses)) {
		mood = Calm
	}
	pose := mascotPoses[mood]
	if m&Blink != 0 && (mood == Calm || mood == Worried) {
		pose.rows[5] = ".....MMMMMMMMMMMMMMMMMMM...."
		pose.rows[6] = ".MMMM.MMMM.....MM.....MM...."
		if mood == Worried {
			pose.rows[7] = ".MMMMMMMMMMMMMMMMMMMMMMM...."
		}
	}
	if m&Perk != 0 {
		copy(pose.rows[:], perkEars[mood])
	}
	return pose
}

func MascotCompact(l Look, d Depth) []string {
	if d == Basic {
		return nil
	}
	pose := poseOf(l.Mood)
	ink := pose.dark
	if l.Light {
		ink = pose.light
	}
	start := "\x1b[0;" + ink.FG(d, "") + "m"
	glyphs := []rune(quads)
	lines := make([]string, MascotCompactHeight)
	for y := range lines {
		top, bottom := pose.rows[2*y], pose.rows[2*y+1]
		var line strings.Builder
		line.WriteString(start)
		for x := 0; x < len(top); x += 2 {
			var bits int
			for _, pixel := range [4]byte{top[x], top[x+1], bottom[x], bottom[x+1]} {
				bits <<= 1
				if pixel == 'M' {
					bits++
				}
			}
			line.WriteRune(glyphs[bits])
		}
		line.WriteString("\x1b[0m")
		lines[y] = line.String()
	}
	return lines
}

// MascotPath: та же поза контуром для SVG 28x20, пиксель 1x2.
func MascotPath(m Mood) string {
	var b strings.Builder
	for y, row := range poseOf(m).rows {
		for x := 0; x < len(row); x++ {
			n := len(row[x:]) - len(strings.TrimLeft(row[x:], "M"))
			if n > 0 {
				fmt.Fprintf(&b, "M%d %dh%dv2h-%dz", x, y*2, n, n)
				x += n
			}
		}
	}
	return b.String()
}
