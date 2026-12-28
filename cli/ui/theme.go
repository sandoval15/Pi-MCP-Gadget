package ui

import "github.com/gdamore/tcell/v2"

// theme son los colores de la pantalla. Las consolas anteriores a Windows 10
// solo tienen 16: se eligen a mano porque el más parecido no siempre se lee.
type theme struct {
	back, panel, plain, dim, border tcell.Color
	accent, command, ok             tcell.Color
	warn, bad, stamp                tcell.Color
	snoreColor                      tcell.Color
	gradient                        []tcell.Color
	colors                          map[rune]tcell.Color
	rich                            bool
}

func themeFor(colors int) theme {
	if colors <= 16 {
		return theme{
			back: tcell.ColorBlack, panel: tcell.ColorBlack, plain: tcell.ColorSilver, dim: tcell.ColorSilver, border: tcell.ColorGray,
			accent: tcell.ColorFuchsia, command: tcell.ColorAqua, ok: tcell.ColorLime, warn: tcell.ColorYellow, bad: tcell.ColorRed, stamp: tcell.ColorBlack,
			snoreColor: tcell.ColorAqua,
			gradient:   []tcell.Color{tcell.ColorFuchsia, tcell.ColorPurple, tcell.ColorBlue, tcell.ColorAqua},
			colors:     mascotColors16,
		}
	}
	return theme{
		back: hex(0x12131c), panel: hex(0x1a1c29), plain: hex(0xd5d8e6), dim: hex(0x8a90a8), border: hex(0x3d4259),
		accent: hex(0xff5c9a), command: hex(0x5cc8ff), ok: hex(0x5ee6a0), warn: hex(0xffc861), bad: hex(0xff6b6b), stamp: hex(0x12131c),
		snoreColor: hex(0x1fa8e8),
		gradient:   []tcell.Color{hex(0xff4d8d), hex(0xb45cff), hex(0x4d9dff), hex(0x3de0d0)},
		colors:     mascotColors,
		rich:       true,
	}
}

// blend recorre el degradado de ida y vuelta: pos 0 y 1 son el mismo color,
// así la animación no da saltos.
func (t theme) blend(pos float64) tcell.Color {
	pos -= float64(int(pos))
	if pos < 0 {
		pos++
	}
	if pos > 0.5 {
		pos = 1 - pos
	}
	at := pos * 2 * float64(len(t.gradient)-1)
	i := int(at)
	if i >= len(t.gradient)-1 {
		return t.gradient[len(t.gradient)-1]
	}
	if !t.rich {
		return t.gradient[int(at+0.5)]
	}
	r1, g1, b1 := t.gradient[i].RGB()
	r2, g2, b2 := t.gradient[i+1].RGB()
	f := at - float64(i)
	mix := func(a, b int32) int32 { return a + int32(f*float64(b-a)) }
	return tcell.NewRGBColor(mix(r1, r2), mix(g1, g2), mix(b1, b2))
}
