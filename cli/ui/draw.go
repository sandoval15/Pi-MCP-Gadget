package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

const (
	minWidth, minHeight = 60, 22
	maxWidth            = 110
)

// view añade a la pantalla lo que falta para dibujar. Solo se usan caracteres
// de la página de códigos 437: los tienen hasta las fuentes de las consolas viejas.
type view struct {
	tcell.Screen
	theme
}

func Draw(s tcell.Screen, m *Model, now time.Time) {
	v := &view{s, themeFor(s.Colors())}
	s.SetStyle(v.on(v.plain))
	s.Clear()
	defer s.Show()

	width, height := s.Size()
	if width < minWidth || height < minHeight {
		v.put(1, 1, width-2, v.on(v.warn), fmt.Sprintf("Agranda la ventana: %dx%d, mínimo %dx%d", width, height, minWidth, minHeight))
		return
	}
	w := min(width-2, maxWidth)
	x := (width - w) / 2
	seconds := float64(now.UnixMilli()%3_600_000) / 1000

	v.mascot(x+1, 0, m.mood, now.Sub(m.since))
	side := x + snoreWidth + mascotWidth + 4
	v.status(side, 3, x+w-side-1, m, seconds)
	v.panelBox(x, mascotRows, w, height-mascotRows-1, m, seconds)
	v.keys(x+1, height-1, w-2, m)
}

func (v *view) on(c tcell.Color) tcell.Style {
	return tcell.StyleDefault.Foreground(c).Background(v.back)
}

func (v *view) in(c tcell.Color) tcell.Style {
	return tcell.StyleDefault.Foreground(c).Background(v.panel)
}

// put escribe una línea recortada a w y devuelve la columna siguiente.
func (v *view) put(x, y, w int, st tcell.Style, s string) int {
	runes := []rune(visible(s))
	if len(runes) > w {
		if w < 1 {
			return x
		}
		runes = append(runes[:w-1], '»')
	}
	for _, r := range runes {
		v.SetContent(x, y, r, nil, st)
		x++
	}
	return x
}

func (v *view) status(x, y, w int, m *Model, seconds float64) {
	if m.Phase == Connecting {
		v.put(x, y, w, v.on(v.warn).Bold(true), "■ Buscando la Pi")
		v.put(x, y+1, w, v.on(v.dim), "■ Conecta el cable USB")
	} else {
		v.put(x, y, w, v.on(v.ok).Bold(true), "■ Conectada")
		if m.Auto {
			v.put(x, y+1, w, v.on(v.warn).Bold(true), "■ Modo automático")
		} else {
			v.put(x, y+1, w, v.on(v.dim), "■ Pregunta cada comando")
		}
	}

	// El cable: un pulso que viaja de la Pi a la computadora.
	v.put(x, y+3, 2, v.on(v.plain), "Pi")
	length := min(w-6, 30)
	pulse := int(seconds*14) % (length + 6)
	for i := 0; i < length; i++ {
		c, r := v.border, '─'
		if d := pulse - i; m.Phase != Connecting && d >= 0 && d < 5 {
			c = v.blend(0.5 - float64(d)/10)
			if d == 0 {
				r = '■'
			}
		}
		v.SetContent(x+3+i, y+3, r, nil, v.on(c))
	}
	v.put(x+4+length, y+3, 2, v.on(v.plain), "PC")
}

func (v *view) box(x, y, w, h int, title string, border tcell.Color) {
	st := v.in(border)
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			r := ' '
			switch top, bottom, left, right := row == 0, row == h-1, col == 0, col == w-1; {
			case top && left:
				r = '┌'
			case top && right:
				r = '┐'
			case bottom && left:
				r = '└'
			case bottom && right:
				r = '┘'
			case top || bottom:
				r = '─'
			case left || right:
				r = '│'
			}
			v.SetContent(x+col, y+row, r, nil, st)
		}
	}
	v.put(x+2, y, w-4, v.in(v.plain).Bold(true), " "+title+" ")
}

// panelBox es el recuadro del comando: su borde dice qué está pasando.
func (v *view) panelBox(x, y, w, h int, m *Model, seconds float64) {
	left := fmt.Sprintf("quedan %d s", int(m.Left.Seconds()))
	spin := string([]rune(`|/-\`)[int(seconds*8)%4])
	inner, top, rows := w-4, y+1, h-2
	buttons := y + h - 2
	switch {
	case m.Confirm:
		v.box(x, y, w, h, "Modo automático", v.warn)
		at := v.button(x+2, buttons, "S", "Activar", v.warn)
		v.button(at+2, buttons, "N", "Cancelar", v.dim)
		rows -= 2
	case m.Phase == Connecting:
		v.box(x, y, w, h, "Conexión", v.border)
		v.put(x+2, y+2, inner, v.in(v.warn), spin+" Esperando a la Pi en 10.55.0.1")
		v.bar(x+2, y+4, inner, seconds)
		return
	case m.Phase == Asking:
		v.box(x, y, w, h, "Claude quiere ejecutar · "+left, v.accent)
		at := v.button(x+2, buttons, "S", "Permitir", v.ok)
		at = v.button(at+2, buttons, "N", "Rechazar", v.bad)
		v.button(at+2, buttons, "A", "Automático", v.warn)
		rows -= 2
	case m.Phase == Running:
		v.box(x, y, w, h, "Ejecutando "+spin+" "+left, v.ok)
		v.bar(x+2, top, inner, seconds)
		top, rows = top+1, rows-1
	default:
		v.box(x, y, w, h, "Comando", v.border)
	}
	v.content(x+2, top, inner, rows, m)
}

// bar es una barra sin fin: un tramo de color que recorre la línea.
func (v *view) bar(x, y, w int, seconds float64) {
	head := int(seconds*30) % (w + 16)
	for i := 0; i < w; i++ {
		c := v.border
		if d := head - i; d >= 0 && d < 16 {
			c = v.blend(0.5 - float64(d)/32)
		}
		v.SetContent(x+i, y, '▄', nil, v.in(c))
	}
}

func (v *view) keys(x, y, w int, m *Model) {
	auto := "A automático"
	if m.Auto {
		auto = "A volver a preguntar"
	}
	v.put(x, y, w, v.on(v.dim), auto+"   Flechas desplazar   Esc salir")
}

func (v *view) button(x, y int, key, label string, c tcell.Color) int {
	x = v.put(x, y, 3, tcell.StyleDefault.Foreground(v.stamp).Background(c), " "+key+" ")
	return v.put(x+1, y, 40, v.in(c), label)
}

type styled struct {
	text  string
	style tcell.Style
}

func (v *view) lines(m *Model, w int) []styled {
	var out []styled
	add := func(st tcell.Style, first, rest, s string) {
		for i, line := range wrap(s, w-len(first)) {
			if i > 0 {
				first = rest
			}
			out = append(out, styled{first + line, st})
		}
	}
	if m.Confirm {
		add(v.in(v.warn), "", "", "Claude ejecutará comandos en esta PC sin preguntarte.")
		add(v.in(v.dim), "", "", "Pulsa A otra vez para volver a preguntar.")
		if m.Admin {
			add(v.in(v.bad).Bold(true), "", "", "Se abrió como administrador: los comandos también lo serán.")
		}
		return out
	}
	if m.Command == "" {
		if m.Phase == Waiting {
			add(v.in(v.dim), "", "", "Claude no ha pedido nada todavía.")
			add(v.in(v.dim), "", "", "Al cerrar esta ventana, nadie puede ejecutar comandos aquí.")
		}
		return out
	}
	add(v.in(v.command).Bold(true), "> ", "  ", m.Command)
	if m.Cwd != "" {
		add(v.in(v.dim), "  ", "  ", "en "+m.Cwd)
	}
	for _, line := range m.Output {
		c := v.plain
		if line.Err {
			c = v.bad
		}
		add(v.in(c), "", "", line.Text)
	}
	if r := m.Result; r != nil {
		took := fmt.Sprintf("%.1f s", r.Took.Seconds())
		switch {
		case r.Rejected:
			add(v.in(v.warn), "", "", "■ Rechazado: no se ejecutó")
		case r.Code != 0:
			add(v.in(v.bad), "", "", fmt.Sprintf("x Terminó con código %d en %s", r.Code, took))
		default:
			add(v.in(v.ok), "", "", "√ Terminó en "+took)
		}
	}
	return out
}

// content enseña el comando y su salida. Si no cabe, avisa: aprobar un comando
// que no se ve entero no sirve de nada.
func (v *view) content(x, y, w, h int, m *Model) {
	lines := v.lines(m, w)
	last := max(0, len(lines)-h)
	if !m.pinned || m.scroll > last {
		m.scroll = last
	}
	m.scroll = max(0, m.scroll)
	for i := 0; i < h && m.scroll+i < len(lines); i++ {
		v.put(x, y+i, w, lines[m.scroll+i].style, lines[m.scroll+i].text)
	}
	if hidden := last - m.scroll; hidden > 0 {
		note := fmt.Sprintf(" Faltan %d líneas: baja con las flechas ", hidden+1)
		for i := 0; i < w; i++ {
			v.SetContent(x+i, y+h-1, ' ', nil, v.in(v.plain))
		}
		v.put(x, y+h-1, w, tcell.StyleDefault.Foreground(v.stamp).Background(v.warn), note)
	}
}

// visible cambia los caracteres de control, que podrían ocultar parte del comando.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r < 0x20, r >= 0x7f && r < 0xa0, r >= 0x200b && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0xfeff:
			return '?'
		}
		return r
	}, s)
}

func wrap(s string, w int) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		runes := []rune(line)
		for len(runes) > w {
			out = append(out, string(runes[:w]))
			runes = runes[w:]
		}
		out = append(out, string(runes))
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
