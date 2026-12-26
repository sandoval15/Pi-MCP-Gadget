# Elección de tecnología

> Decidido el 2026-12-26: **Go**, con el protocolo MCP escrito a mano sobre la biblioteca estándar.

## Qué tiene que cumplir

- **Pi Zero W**: ARMv6 y 512 MB de RAM.
- **Relay** en el equipo anfitrión, posiblemente de 32 bits.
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
| Windows de 32 bits | Windows 10+ | Windows 10+; Windows 7 con un target aparte | Existe el target | Falta un MinGW de 32 bits | Falta un MinGW de 32 bits |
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

Sin medir en la Pi: el SDK oficial, los otros lenguajes y el túnel.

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
y del relay. El relay podría escribirse en otro lenguaje, porque solo comparte el protocolo.

## Fuentes

- [SDK oficiales de MCP](https://modelcontextprotocol.io/docs/sdk)
- [Requisitos mínimos de Go](https://go.dev/wiki/MinimumRequirements)
- [Plataformas de Rust](https://doc.rust-lang.org/stable/rustc/platform-support.html)
- [Notas de Zig 0.16](https://ziglang.org/download/0.16.0/release-notes.html)
