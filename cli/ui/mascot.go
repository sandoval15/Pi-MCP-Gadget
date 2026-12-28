package ui

import (
	"math"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Mood es lo que hace la mascota: duerme cuando no pasa nada, da un salto al
// llegar un comando y después se queda despierta.
type Mood int

const (
	Asleep Mood = iota
	Waking
	Awake
)

const (
	mascotWidth  = 28
	mascotHeight = 24
	headroom     = 4 // puntos libres encima, para el salto
	mascotRows   = (mascotHeight + headroom) / 2
	snore        = 6 // columnas a la izquierda, para las zzz

	wakeTime = 1100 * time.Millisecond
)

// Cada letra es un color de mascotColors y el punto es transparente.
var mascot = [mascotHeight]string{
	"............yy..yy..........",
	"............yy..yy..yy......",
	".........oo..y..y...yy......",
	"........oppo.oooooo.yoo.....",
	".......opppoopppppoooppo....",
	".......oppoppppppppoopppo...",
	"......oppopppppppppqopppo...",
	"..ooo.oppopppppppppqoppqo...",
	".ogggooppoppppppppqqoppqo...",
	"oggggggoppopppppppqoppqqoo..",
	".ogghhggopppoppppqqopqqohgo.",
	"..oogggggoqqqoqqqoqqqoohgggo",
	"...oogghggoooooooooohhgggggo",
	"..oOoggggggohhhhhoggggghggo.",
	".oOOOogggooOOOoggggggoogggo.",
	".oOOOOoooOOOOOOoggghggooooo.",
	"oOOOOOOOOOOOOOOOogggggodddo.",
	"oOOOOOOOOOOOOOOOOooggooddddo",
	"oOOOOOOOOOOOOOOOOOOoOOOddddo",
	"oOOOOOOOOOOOOOOOOOOOOOOddddo",
	"oOOOOOOOOOOOOOOOOOOOOOOddddo",
	".oOOOOOOOOOOOOOOOOOOOOddddo.",
	"..oOOOOOOOOOOOOOOOOOOddddo..",
	"...oooooooooooooooooooooo...",
}

// Las caras se pintan encima, desde la fila faceTop.
const (
	faceTop  = 17
	bellyRow = 21 // fila que desaparece al encogerse
	neckRow  = 15
)

var (
	faceAsleep = []string{
		"",
		"...e...e......e...e",
		"....eee........eee",
	}
	faceAwake = []string{
		"....we.........we",
		"....ee.........ee",
		"....ee..e...e..ee",
		"..qq.....eee.....qq",
	}
	faceBlink = []string{
		"",
		"",
		"...eeee.e...e.eeee",
		"..qq.....eee.....qq",
	}
)

func (v *view) mascot(x, y int, mood Mood, age time.Duration) {
	seconds := age.Seconds()
	lift, squash, face := 0, 0, faceAwake
	switch mood {
	case Asleep:
		face = faceAsleep
		if math.Mod(seconds, 3.2) > 1.6 {
			squash = 1
		}
		v.snore(x, y, seconds)
	case Waking:
		lift, squash = hop(seconds / wakeTime.Seconds())
	case Awake:
		if math.Mod(seconds, 2.4) > 1.2 {
			squash = 1
		}
		if math.Mod(seconds, 3.7) > 3.5 {
			face = faceBlink
		}
	}

	p := newPixels(mascotWidth, mascotHeight+headroom)
	paint := func(row int, line string) {
		at := headroom + row - lift
		switch {
		case squash > 1 && row <= neckRow:
			at += 2
		case squash > 0 && row <= bellyRow:
			at++
		}
		for col, r := range line {
			if c, ok := v.colors[r]; ok {
				p.set(col, at, c)
			}
		}
	}
	// De abajo arriba: al encogerse, cada fila tapa a la que tiene debajo.
	for row := mascotHeight - 1; row >= 0; row-- {
		paint(row, mascot[row])
	}
	for i, line := range face {
		paint(faceTop+i, line)
	}
	v.pixels(x+snore, y, p)
}

// hop es el salto: se agacha, sube, cae, se aplasta y rebota un poco.
func hop(t float64) (lift, squash int) {
	arc := func(from, to, height float64) int {
		at := (t - from) / (to - from)
		return int(math.Round(4 * height * at * (1 - at)))
	}
	switch {
	case t < 0.18:
		return 0, 2
	case t < 0.6:
		return arc(0.18, 0.6, headroom), 0
	case t < 0.72:
		return 0, 2
	case t < 0.92:
		return arc(0.72, 0.92, 2), 0
	}
	return 0, 1
}

// snore suelta una z cada medio segundo; suben y se agrandan.
func (v *view) snore(x, y int, seconds float64) {
	step := int(seconds*2) % 6
	for i, z := range []struct {
		dx, dy int
		r      rune
	}{{6, 5, 'z'}, {4, 3, 'z'}, {1, 1, 'Z'}} {
		if step > i {
			v.SetContent(x+z.dx, y+z.dy, z.r, nil, v.on(v.snoreColor).Bold(true))
		}
	}
}

func hex(c int32) tcell.Color { return tcell.NewHexColor(c) }

var mascotColors = map[rune]tcell.Color{
	'o': hex(0x3a1a4d), 'O': hex(0xffa347), 'd': hex(0xff8636),
	'p': hex(0xff7096), 'q': hex(0xe85584), 'g': hex(0x62bd2f), 'h': hex(0x2f9a45),
	'y': hex(0xffd23a), 'e': hex(0x3a1020), 'w': hex(0xffffff),
}

// Con 16 colores no hay naranja: el amarillo es lo que más se le acerca.
var mascotColors16 = map[rune]tcell.Color{
	'o': tcell.ColorBlack, 'O': tcell.ColorYellow, 'd': tcell.ColorOlive,
	'p': tcell.ColorFuchsia, 'q': tcell.ColorPurple, 'g': tcell.ColorLime, 'h': tcell.ColorGreen,
	'y': tcell.ColorWhite, 'e': tcell.ColorBlack, 'w': tcell.ColorWhite,
}
