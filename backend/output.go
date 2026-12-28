package backend

import (
	"fmt"
	"strings"
)

const keepPart = 8 << 10

// output guarda el principio y el final de lo que escribe un comando, para que
// una salida enorme no agote la memoria de la Pi.
type output struct {
	head, tail []byte
	dropped    int
}

func (o *output) Write(p []byte) (int, error) {
	n := len(p)
	room := min(keepPart-len(o.head), len(p))
	o.head = append(o.head, p[:room]...)
	o.tail = append(o.tail, p[room:]...)
	if extra := len(o.tail) - keepPart; extra > 0 {
		o.dropped += extra
		o.tail = append(o.tail[:0], o.tail[extra:]...)
	}
	return n, nil
}

func (o *output) String() string {
	if o.dropped == 0 {
		return clean(append(o.head[:len(o.head):len(o.head)], o.tail...))
	}
	return fmt.Sprintf("%s\n[... %d bytes omitidos ...]\n%s", clean(o.head), o.dropped, clean(o.tail))
}

func clean(b []byte) string { return strings.ToValidUTF8(string(b), "\uFFFD") }
