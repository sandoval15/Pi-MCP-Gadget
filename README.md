# Pi MCP Gadget

Servidor MCP para una **Raspberry Pi Zero W**, que después servirá a un gadget USB con la misma Pi para
usar Claude Code.

**Estado:** en diseño. Falta elegir el lenguaje: ver [docs/tecnologia.md](docs/tecnologia.md).

## Etapas

1. **Servidor MCP en la Pi**: estado de la placa, archivos y ejecución de comandos, publicado por un túnel
   HTTPS y protegido con token.
2. **Gadget USB**: la Pi conectada por USB a un equipo, con un relay en ese equipo que habla con el servidor.
