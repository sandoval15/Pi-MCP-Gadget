package ui

import "strings"

var logo = join(
	letter{"#####.", "##..##", "##..##", "##..##", "#####.", "##....", "##....", "##...."},
	letter{"####", ".##.", ".##.", ".##.", ".##.", ".##.", ".##.", "####"},
	letter{"....", "....", "....", "####", "####", "....", "....", "...."},
	letter{"##...##", "###.###", "#######", "##.#.##", "##.#.##", "##...##", "##...##", "##...##"},
	letter{".####.", "##..##", "##....", "##....", "##....", "##....", "##..##", ".####."},
	letter{"#####.", "##..##", "##..##", "##..##", "#####.", "##....", "##....", "##...."},
)

const logoWidth = 43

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
	p := newPixels(logoWidth, len(logo))
	for row, line := range logo {
		for col, dot := range line {
			if dot == '#' {
				p.set(col, row, v.blend(float64(col)/90+float64(row)/60-shift))
			}
		}
	}
	v.pixels(x, y, p)
}
