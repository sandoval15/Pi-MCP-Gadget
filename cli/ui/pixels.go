package ui

import "github.com/gdamore/tcell/v2"

const empty = tcell.ColorDefault

// pixels es un dibujo de color por punto. Cada carácter de la consola enseña
// dos puntos, uno encima de otro, así que salen casi cuadrados.
type pixels struct {
	w, h int
	dots []tcell.Color
}

func newPixels(w, h int) *pixels { return &pixels{w, h, make([]tcell.Color, w*h)} }

func (p *pixels) set(x, y int, c tcell.Color) {
	if x >= 0 && x < p.w && y >= 0 && y < p.h {
		p.dots[y*p.w+x] = c
	}
}

func (v *view) pixels(x, y int, p *pixels) {
	for row := 0; row+1 < p.h; row += 2 {
		for col := 0; col < p.w; col++ {
			top, bottom := p.dots[row*p.w+col], p.dots[(row+1)*p.w+col]
			st, r := v.on(top), '▀'
			switch {
			case top == empty && bottom == empty:
				continue
			case top == bottom:
				st, r = v.on(v.back).Background(top), ' '
			case top == empty:
				st, r = v.on(bottom), '▄'
			case bottom != empty:
				st = st.Background(bottom)
			}
			v.SetContent(x+col, y+row/2, r, nil, st)
		}
	}
}
