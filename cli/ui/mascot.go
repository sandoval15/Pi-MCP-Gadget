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
	mascotWidth  = 20
	mascotHeight = 18
	mascotMargin = 1 // columnas libres a la izquierda
	headroom     = 2 // puntos libres encima, para el salto
	footroom     = 2 // puntos libres debajo
	snoreWidth   = 7 // puntos libres a la derecha, para las z
	mascotRows   = (headroom + mascotHeight + footroom) / 2

	wakeTime = 1100 * time.Millisecond
)

// Cada letra es un color del tema y el punto es transparente.
var mascot = [mascotHeight]string{
	".......y..y..y......",
	".......y..y..y......",
	".....oo.oooo.oo.....",
	"...oppoppppppoppo...",
	"...oppoppppppoqpo...",
	"...opppoppppoqqpo...",
	".oo.oqppoqqoppqo.oo.",
	"oggooooqqqqqqooooggo",
	"oggggggoooooogggggho",
	".ohggggghoohgggggho.",
	".oOohhhooOOoohhhodo.",
	"oOOOoooOOOOOOoooOddo",
	"oOOOOOOOOOOOOOOOOddo",
	"oOOOOOOOOOOOOOOOOddo",
	"oOOOOOOOOOOOOOOOOddo",
	"oOOOOOOOOOOOOOOOdddo",
	".oOOOOOOOOOOOOOdddo.",
	"..oooooooooooooooo..",
}

// Las caras se pintan encima, desde la fila faceTop.
const (
	faceTop  = 12
	bellyRow = 15 // fila que desaparece al encogerse
	neckRow  = 11
)

var (
	faceAsleep = []string{
		"",
		"....e..e...e..e",
		".....ee.....ee",
	}
	faceAwake = []string{
		".....we.....we",
		".....ee.e.e.ee",
		"...qq....e....qq",
	}
	faceBlink = []string{
		"",
		".....ee.e.e.ee",
		"...qq....e....qq",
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

	p := newPixels(snoreWidth+mascotWidth, headroom+mascotHeight+footroom)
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
	if mood == Asleep {
		v.snore(p, seconds)
	}
	v.pixels(x, y, p)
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
		return arc(0.72, 0.92, 1), 0
	}
	return 0, 1
}

// Las dos z, de abajo arriba. Con menos de 4 puntos ya no parecen una z.
var zs = [][2]int{{17, 4}, {22, 0}}

var z = []string{"####", "..#.", ".#..", "####"}

// snore suelta una z, luego otra más arriba, y se van en el mismo orden.
func (v *view) snore(p *pixels, seconds float64) {
	step := int(seconds*1.6) % 5
	for i, at := range zs {
		if step <= i || step > i+2 {
			continue
		}
		for row, line := range z {
			for col, dot := range line {
				if dot == '#' {
					p.set(at[0]+col, at[1]+row, v.snoreColor)
				}
			}
		}
	}
}

func hex(c int32) tcell.Color { return tcell.NewHexColor(c) }

var mascotColors = map[rune]tcell.Color{
	'o': hex(0x3a1a4d), 'O': hex(0xffa347), 'd': hex(0xff8636),
	'p': hex(0xff7096), 'q': hex(0xe85584), 'g': hex(0x62bd2f), 'h': hex(0x2f9a45),
	'y': hex(0xffd23a), 'e': hex(0x3a1020), 'w': hex(0xffffff),
}

// Con 16 colores no hay naranja: el amarillo es lo que más se le acerca. Van
// planos, porque los tonos de sombra de esas consolas quedan demasiado distintos.
var mascotColors16 = map[rune]tcell.Color{
	'o': tcell.ColorBlack, 'O': tcell.ColorYellow, 'd': tcell.ColorYellow,
	'p': tcell.ColorFuchsia, 'q': tcell.ColorFuchsia, 'g': tcell.ColorLime, 'h': tcell.ColorLime,
	'y': tcell.ColorWhite, 'e': tcell.ColorBlack, 'w': tcell.ColorWhite,
}
