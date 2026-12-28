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

	v.mascot(x, 0, m.mood, now.Sub(m.since))
	side := x + snore + mascotWidth + 1
	if x+w-side >= logoWidth-1 {
		v.logo(side, 3, float64(now.UnixMilli()%12000)/12000)
	}
	v.state(side, 8, x+w-side, m)
	for i := 0; i < w; i++ {
		s.SetContent(x+i, mascotRows, '─', nil, v.on(v.border))
	}
	v.content(x+1, mascotRows+1, w-2, height-mascotRows-1, m)
}

func (v *view) on(c tcell.Color) tcell.Style {
	return tcell.StyleDefault.Foreground(c).Background(v.back)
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

// state es lo que pasa ahora y las teclas que sirven en este momento.
func (v *view) state(x, y, w int, m *Model) {
	left := fmt.Sprintf(" · %d s", int(m.Left.Seconds()))
	switch {
	case m.Confirm:
		v.put(x, y, w, v.on(v.warn).Bold(true), "¿Ejecutar sin preguntarte?")
		at := v.button(x, y+2, "S", "Activar", v.warn)
		v.button(at+2, y+2, "N", "Cancelar", v.dim)
		return
	case m.Phase == Connecting:
		v.put(x, y, w, v.on(v.warn).Bold(true), "Buscando la Pi")
		v.put(x, y+2, w, v.on(v.dim), "Conecta el cable USB")
		return
	case m.Phase == Asking:
		v.put(x, y, w, v.on(v.warn).Bold(true), "Claude quiere ejecutar esto"+left)
		at := v.button(x, y+2, "S", "Permitir", v.ok)
		at = v.button(at+2, y+2, "N", "Rechazar", v.bad)
		v.button(at+2, y+2, "A", "Automático", v.dim)
		return
	case m.Phase == Running:
		v.put(x, y, w, v.on(v.command).Bold(true), "Ejecutando"+left)
	default:
		v.put(x, y, w, v.on(v.ok).Bold(true), "Conectada")
	}
	if m.Auto {
		v.button(x, y+2, "A", "Modo automático: apagar", v.warn)
	} else {
		v.button(x, y+2, "A", "Automático", v.dim)
	}
}

func (v *view) button(x, y int, key, label string, c tcell.Color) int {
	x = v.put(x, y, 3, tcell.StyleDefault.Foreground(v.stamp).Background(c), " "+key+" ")
	return v.put(x+1, y, 40, v.on(c), label)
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
		add(v.on(v.warn), "", "", "Claude ejecutará comandos en esta PC sin preguntarte, hasta que pulses A otra vez.")
		if m.Admin {
			add(v.on(v.bad).Bold(true), "", "", "Este programa se abrió como administrador: los comandos también lo serán.")
		}
		return out
	}
	if m.Command == "" {
		if m.Phase == Waiting {
			add(v.on(v.dim), "", "", "Nadie puede ejecutar comandos aquí cuando cierres esta ventana.")
		}
		return out
	}
	add(v.on(v.command).Bold(true), "> ", "  ", m.Command)
	if m.Cwd != "" {
		add(v.on(v.dim), "  ", "  ", "en "+m.Cwd)
	}
	for _, line := range m.Output {
		c := v.plain
		if line.Err {
			c = v.bad
		}
		add(v.on(c), "", "", line.Text)
	}
	if r := m.Result; r != nil {
		took := fmt.Sprintf("%.1f s", r.Took.Seconds())
		switch {
		case r.Rejected:
			add(v.on(v.warn), "", "", "■ Rechazado: no se ejecutó")
		case r.Code != 0:
			add(v.on(v.bad), "", "", fmt.Sprintf("x Terminó con código %d en %s", r.Code, took))
		default:
			add(v.on(v.ok), "", "", "√ Terminó en "+took)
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
			v.SetContent(x+i, y+h-1, ' ', nil, v.on(v.plain))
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
