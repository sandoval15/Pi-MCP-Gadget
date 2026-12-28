package ui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Cada # es medio carácter de alto: con ▀ se pintan dos filas en una, la de
// arriba con el color de letra y la de abajo con el de fondo.
var logo = join(
	letter{"#####.", "##..##", "##..##", "##..##", "#####.", "##....", "##....", "##...."},
	letter{"####", ".##.", ".##.", ".##.", ".##.", ".##.", ".##.", "####"},
	letter{"....", "....", "....", "####", "####", "....", "....", "...."},
	letter{"##...##", "###.###", "#######", "##.#.##", "##.#.##", "##...##", "##...##", "##...##"},
	letter{".####.", "##..##", "##....", "##....", "##....", "##....", "##..##", ".####."},
	letter{"#####.", "##..##", "##..##", "##..##", "#####.", "##....", "##....", "##...."},
)

type letter [8]string

func join(letters ...letter) letter {
	var rows letter
	for i := range rows {
		parts := make([]string, len(letters))
		for j, l := range letters {
			parts[j] = l[i]
		}
		rows[i] = strings.Join(parts, "..")
	}
	return rows
}

func (v *view) logo(x, y int, shift float64) {
	for row := 0; row < len(logo); row += 2 {
		for col := range logo[row] {
			color := func(r int) tcell.Color {
				if logo[r][col] != '#' {
					return v.back
				}
				return v.blend(float64(col)/90 + float64(r)/60 - shift)
			}
			top, bottom := color(row), color(row+1)
			if top == v.back && bottom == v.back {
				continue
			}
			v.SetContent(x+col, y+row/2, '▀', nil, tcell.StyleDefault.Foreground(top).Background(bottom))
		}
	}
}
