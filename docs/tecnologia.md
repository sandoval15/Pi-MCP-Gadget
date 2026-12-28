# Elección de tecnología

> Decidido el 2026-12-26: **Go**, con el protocolo MCP escrito a mano sobre la biblioteca estándar.
>
> Decidido el 2026-12-27: el programa de la computadora, también en Go, pero con la **1.20** y **tcell**.

## Qué tiene que cumplir

- **Pi Zero W**: ARMv6 y 512 MB de RAM.
- **Programa en la computadora** a la que se conecta, que puede ser de 32 bits y con un Windows viejo.
- El servidor queda expuesto por un túnel y ejecuta comandos: los fallos de memoria cuentan como
  fallos de seguridad.
- La parte USB la hace el kernel de Linux (configfs y dispositivos como `/dev/hidg0` o `/dev/ttyGS0`).
  El programa lee y escribe ficheros, así que esta parte no obliga a usar C.

## Comparación

| | Go | Rust | Zig | C++ | C |
|---|---|---|---|---|---|
| SDK oficial de MCP | Tier 1 | Tier 1 | No está en la lista | No está en la lista | No está en la lista |
| HTTP y JSON en la biblioteca estándar | Sí | No | Sí | No | No |
| ARMv6 Linux | `GOARM=6` | Tier 2: se garantiza que compila, no que se prueba | Compila cruzado | Falta un compilador cruzado | Falta un compilador cruzado |
| Windows de 32 bits | Windows 10+; Windows 7 con Go 1.20 | Windows 10+; Windows 7 con un target aparte | Existe el target | Falta un MinGW de 32 bits | Falta un MinGW de 32 bits |
| Seguridad de memoria | Sí, con GC | Sí, sin GC | Parcial | Manual | Manual |
| Instalado en este equipo | 1.26.4 | No | No | gcc, solo 64 bits | gcc, solo 64 bits |

## Medido en este equipo

Servidor HTTP vacío en Go, sin dependencias y con `-ldflags "-s -w"`:

| Destino | Tamaño |
|---|---|
| linux/arm (ARMv6) | 5,6 MB |
| windows/386 | 5,7 MB |
| linux/386 | 5,6 MB |

Este servidor en la Pi Zero W real (Rev 1.1, 426 MB útiles), con la herramienta `status` y 500 llamadas
seguidas hechas desde la propia Pi, sin túnel:

| Medida | Valor |
|---|---|
| RAM en reposo | 5,4 MB |
| RAM tras 500 llamadas | 10,2 MB |
| Tiempo de respuesta, mediana | 9,5 ms |
| Tiempo de respuesta, percentil 95 | 17 ms |
| Binario | 6,0 MB |

Con todo instalado, el 2026-12-28 y en reposo: `pi-mcp`, `pi-panel` y `pi-backend` ocupan unos 6 MB de RAM cada uno,
y el túnel (`tailscaled`), 33 MB. Quedaban 294 MB disponibles.

Sin medir en la Pi: el SDK oficial y los otros lenguajes.

## Implicaciones

- **Go**: un solo compilador ya instalado saca los dos binarios. Permite escribir MCP a mano sobre
  `net/http` y `encoding/json`, sin dependencias. A cambio, binarios de varios MB y un GC.
- **Rust**: sin GC y con más control sobre el tamaño y los errores. Hay que instalar el toolchain y un
  enlazador cruzado. Sin HTTP ni JSON en `std`, toca usar crates o escribir también esas capas. El SDK
  oficial usa tokio.
- **Zig**: muy buena compilación cruzada, pero sigue antes de la 1.0 y cambia: la 0.16 rehízo toda la E/S.
- **C y C++**: el mayor control y los binarios más pequeños, pero con memoria manual en un servicio
  expuesto que ejecuta comandos.

## Decisión

**Go**, sin dependencias. La RAM no obliga a evitar el GC y el mismo compilador saca los binarios de la Pi
y de la computadora. El programa de la computadora podría escribirse en otro lenguaje, porque solo comparte
[el protocolo](exec.md#escribir-otro-cliente).

## El programa de la computadora

Tiene que abrirse en cualquier equipo sin instalar nada, también en Windows Server 2012, y dibujar una pantalla con
color.

- **Go 1.20**: es la última versión que admite Windows 7, 8 y Server 2008 R2 y 2012; desde la 1.21 hace falta
  Windows 10 o Server 2016. Por eso `cli/` es un módulo aparte: el resto usa Go 1.26. A cambio, esa versión ya no
  recibe correcciones. El programa solo se conecta a la Pi, por el cable, y eso limita lo expuesto.
- **tcell 2.7.4**: en las consolas sin secuencias VT dibuja con la API de Windows y 16 colores. Las versiones
  más nuevas exigen un Go posterior.
- **Bubble Tea** se descartó: su versión 2 exige un Go más nuevo y secuencias VT, que la consola de Server 2012 no
  entiende.
- **Un solo `.exe` de 32 bits**, de 5,5 MB, que también sirve en los Windows de 64 bits.

Esas versiones viejas de Windows están sin probar en un equipo real.

## Fuentes

- [SDK oficiales de MCP](https://modelcontextprotocol.io/docs/sdk)
- [Requisitos mínimos de Go](https://go.dev/wiki/MinimumRequirements)
- [Plataformas de Rust](https://doc.rust-lang.org/stable/rustc/platform-support.html)
- [Notas de Zig 0.16](https://ziglang.org/download/0.16.0/release-notes.html)
