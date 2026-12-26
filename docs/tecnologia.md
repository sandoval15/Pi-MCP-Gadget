# Elección de tecnología

> Consultado el 2026-12-26. **[ABIERTO]** Falta decidir. **[PROPUESTA]** Go.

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

El prototipo con el SDK oficial y la herramienta `status` pesa 8,8 MB en ARMv6. No se han medido los otros
lenguajes ni el consumo de RAM en la Pi real.

## Implicaciones

- **Go**: un solo compilador ya instalado saca los dos binarios. Permite escribir MCP a mano sobre
  `net/http` y `encoding/json`, sin dependencias. A cambio, binarios de varios MB y un GC.
- **Rust**: sin GC y con más control sobre el tamaño y los errores. Hay que instalar el toolchain y un
  enlazador cruzado. Sin HTTP ni JSON en `std`, toca usar crates o escribir también esas capas. El SDK
  oficial usa tokio.
- **Zig**: muy buena compilación cruzada, pero sigue antes de la 1.0 y cambia: la 0.16 rehízo toda la E/S.
- **C y C++**: el mayor control y los binarios más pequeños, pero con memoria manual en un servicio
  expuesto que ejecuta comandos.

## Propuesta

**Go** para las dos etapas.

Elegir **Rust** si aprender Rust es parte del objetivo, si el relay tiene que ser muy pequeño o si el
anfitrión puede ser un Windows 7. También caben los dos: el servidor en Go y el relay en Rust, porque solo
comparten el protocolo.

## Fuentes

- [SDK oficiales de MCP](https://modelcontextprotocol.io/docs/sdk)
- [Requisitos mínimos de Go](https://go.dev/wiki/MinimumRequirements)
- [Plataformas de Rust](https://doc.rust-lang.org/stable/rustc/platform-support.html)
- [Notas de Zig 0.16](https://ziglang.org/download/0.16.0/release-notes.html)
