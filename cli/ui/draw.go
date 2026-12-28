package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

const (
	minWidth, minHeight = 60, 20
	maxWidth            = 110
	panelRows           = 7
)

// view añade a la pantalla lo que falta para dibujar. Solo se usan caracteres
// de la página de códigos 437: los tienen hasta las fuentes de las consolas viejas.
type view struct {
	tcell.Screen
	theme
}

// Draw pinta el modelo. elapsed mueve las animaciones.
func Draw(s tcell.Screen, m *Model, elapsed time.Duration) {
	v := &view{s, themeFor(s.Colors())}
	s.SetStyle(v.on(v.text))
	s.Clear()
	defer s.Show()

	width, height := s.Size()
	if width < minWidth || height < minHeight {
		v.put(1, 1, width-2, v.on(v.warn), fmt.Sprintf("Agranda la ventana: %dx%d, mínimo %dx%d", width, height, minWidth, minHeight))
		return
	}
	w := min(width-2, maxWidth)
	x := (width - w) / 2
	seconds := elapsed.Seconds()

	v.logo(x+1, 1, seconds/6)
	v.status(x+45, 1, w-45, m, seconds)
	v.command(x, 6, w, m, seconds)
	top := 6 + panelRows + 2
	v.history(x, top, w, height-top-2, m)
	v.keys(x, height-1, w, m)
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
	if w < 12 {
		return
	}
	if m.Phase == Connecting {
		v.put(x, y, w, v.on(v.warn).Bold(true), "■ Buscando la Pi")
		v.put(x, y+1, w, v.on(v.dim), "Conecta el cable USB")
	} else {
		v.put(x, y, w, v.on(v.ok).Bold(true), "■ Conectada")
		who := m.Host + " · " + m.User
		if m.Admin {
			who += " (admin)"
		}
		v.put(x, y+1, w, v.on(v.dim), who)
	}
	if m.Auto {
		v.put(x, y+2, w, v.on(v.warn).Bold(true), "■ Modo automático")
	} else {
		v.put(x, y+2, w, v.on(v.dim), "■ Pregunta cada comando")
	}

	// El cable: un pulso que viaja de la Pi a la computadora.
	v.put(x, y+3, w, v.on(v.text), "Pi")
	length := min(w-6, 22)
	pulse := int(seconds*14) % (length + 6)
	for i := 0; i < length; i++ {
		c, r := v.border, '─'
		if d := pulse - i; m.Phase != Connecting && d >= 0 && d < 5 {
			c, r = v.blend(0.5-float64(d)/10), '■'
			if d > 0 {
				r = '─'
			}
		}
		v.SetContent(x+3+i, y+3, r, nil, v.on(c))
	}
	v.put(x+4+length, y+3, 2, v.on(v.text), "PC")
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
	v.put(x+2, y, w-4, v.in(v.text).Bold(true), " "+title+" ")
}

func (v *view) command(x, y, w int, m *Model, seconds float64) {
	h := panelRows + 2
	inner := w - 4
	spin := string([]rune(`|/-\`)[int(seconds*8)%4])
	switch m.Phase {
	case Connecting:
		v.box(x, y, w, h, "Conexión", v.border)
		v.put(x+2, y+3, inner, v.in(v.warn), spin+" Esperando a la Pi en 10.55.0.1")
		v.bar(x+2, y+5, inner, seconds)
	case Waiting:
		v.box(x, y, w, h, "Comandos", v.border)
		v.put(x+2, y+3, inner, v.in(v.dim), "Claude no ha pedido nada todavía.")
		v.put(x+2, y+4, inner, v.in(v.dim), "Al cerrar esta ventana, nadie puede ejecutar comandos aquí.")
	case Asking:
		title := fmt.Sprintf("Claude quiere ejecutar · quedan %d s", int(m.Left.Seconds()))
		v.box(x, y, w, h, title, v.accent)
		v.commandText(x+2, y+1, inner, panelRows-2, m)
		v.put(x+2, y+h-3, inner, v.in(v.dim), "en "+m.Cwd)
		at := v.button(x+2, y+h-2, "S", "Permitir", v.ok)
		at = v.button(at+2, y+h-2, "N", "Rechazar", v.bad)
		v.button(at+2, y+h-2, "A", "Automático", v.warn)
	case Running:
		v.box(x, y, w, h, fmt.Sprintf("Ejecutando %s quedan %d s", spin, int(m.Left.Seconds())), v.ok)
		v.put(x+2, y+1, inner, v.in(v.text).Bold(true), oneLine(m.Command))
		v.bar(x+2, y+2, inner, seconds)
		lines := m.Output
		if extra := len(lines) - (panelRows - 2); extra > 0 {
			lines = lines[extra:]
		}
		for i, line := range lines {
			v.put(x+2, y+3+i, inner, v.in(v.dim), line)
		}
	}
	if m.Confirm {
		v.box(x, y, w, h, "Modo automático", v.warn)
		v.put(x+2, y+2, inner, v.in(v.warn).Bold(true), "Claude ejecutará comandos en esta PC sin preguntarte.")
		note := "Tendrán los permisos de " + m.User + "."
		if m.Admin {
			note = "Tendrán permisos de ADMINISTRADOR."
		}
		v.put(x+2, y+3, inner, v.in(v.text), note)
		v.put(x+2, y+4, inner, v.in(v.dim), "Pulsa A otra vez en cualquier momento para volver a preguntar.")
		at := v.button(x+2, y+h-2, "S", "Activar", v.warn)
		v.button(at+2, y+h-2, "N", "Cancelar", v.dim)
	}
}

// commandText enseña el comando entero, con desplazamiento: aprobar algo que no
// se ve completo no sirve de nada.
func (v *view) commandText(x, y, w, rows int, m *Model) {
	lines := wrap(m.Command, w)
	m.Scroll = max(0, min(m.Scroll, len(lines)-rows))
	for i := 0; i < rows && m.Scroll+i < len(lines); i++ {
		v.put(x, y+i, w, v.in(v.text).Bold(true), lines[m.Scroll+i])
	}
	if hidden := len(lines) - m.Scroll - rows; hidden > 0 {
		v.put(x, y+rows-1, w, v.in(v.warn), fmt.Sprintf("Faltan %d líneas por ver: baja con las flechas", hidden+1))
	}
}

func (v *view) button(x, y int, key, label string, c tcell.Color) int {
	x = v.put(x, y, 5, tcell.StyleDefault.Foreground(v.back).Background(c).Bold(v.rich), " "+key+" ")
	return v.put(x, y, len(label)+2, v.in(c), " "+label)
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

func (v *view) history(x, y, w, h int, m *Model) {
	v.box(x, y, w, h, "Historial", v.border)
	if len(m.History) == 0 {
		v.put(x+2, y+1, w-4, v.in(v.dim), "Aquí quedará cada comando y cómo terminó.")
		return
	}
	for i := 0; i < h-2 && i < len(m.History); i++ {
		e := m.History[len(m.History)-1-i]
		mark, c, detail := "√", v.ok, fmt.Sprintf("%.1f s", e.Took.Seconds())
		switch e.Outcome {
		case Failed:
			mark, c = "x", v.bad
		case Rejected:
			mark, c, detail = "■", v.warn, "rechazado"
		}
		if e.Auto {
			detail = "auto  " + detail
		}
		row := y + 1 + i
		v.put(x+2, row, 1, v.in(c).Bold(true), mark)
		v.put(x+4, row, w-8-len(detail), v.in(v.text), oneLine(e.Command))
		v.put(x+w-2-len(detail), row, len(detail), v.in(v.dim), detail)
	}
}

func (v *view) keys(x, y, w int, m *Model) {
	auto := "A automático"
	if m.Auto {
		auto = "A volver a preguntar"
	}
	v.put(x+1, y, w-2, v.on(v.dim), auto+"   Flechas desplazar   Esc salir")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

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
