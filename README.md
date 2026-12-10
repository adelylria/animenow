<p align="center">
  <img src="packaging/icon.png" width="104" alt="Gato del logotipo de animenow">
</p>

<h1 align="center">animenow</h1>

<p align="center">Catálogo personal de anime para Windows y macOS. Explora los estrenos, consulta el horario semanal y lleva un registro de tus capítulos vistos.</p>

![Resultados de Dragon Ball en el directorio de animenow, con portadas y recuentos de episodios](media/directorio.png)

<details>
<summary>Ver la animación de arranque</summary>

<p align="center">
  <img src="media/arranque.gif" width="600" alt="Animación de arranque de animenow con el gato del logotipo, el nombre de la app y la barra de carga">
</p>

</details>

## Descargar

Elige el paquete para tu equipo en la [última versión](https://github.com/adelylria/animenow/releases/latest).

- **Windows x64.** Ejecuta el archivo `animenow-windows-amd64.exe`. Requiere WebView2.
- **macOS.** Elige el ZIP de Apple Silicon o Intel, descomprímelo y abre `animenow.app`. El paquete se distribuye con firma ad hoc.

Para actualizar desde la aplicación, abre **Ajustes → Buscar actualizaciones**. El historial y las preferencias se guardan en tu equipo.

## Qué puedes hacer

- Buscar series por título, filtrar el directorio por género, año y formato, y consultar sus sinopsis y capítulos publicados.
- Abrir un episodio desde Inicio o encontrar la ficha de una serie en el horario semanal.
- Seguir series en **Mi lista**, retomar cada episodio donde lo dejaste y pasar al siguiente al terminar.
- Elegir entre japonés con subtítulos y doblajes en español o catalán, según la disponibilidad de cada capítulo.
- Marcar capítulos como vistos y cambiar el idioma de la interfaz entre español y catalán.

Las fuentes de catálogo y reproducción se detallan en **Ajustes**. El gato del logotipo y la ilustración del buscador se generaron con IA. La pantalla de carga reutiliza el gato y toma como referencia visual el logotipo de AnimeFLV.

## Desarrollo

El proyecto usa Go 1.27.4, Wails, Node.js 24 y pnpm 10. Ejecuta `make dev` para abrir la aplicación y `make test` para comprobar los cambios.

- **Windows.** Con GNU `windres` y WebView2, ejecuta [`scripts/build-windows.ps1`](scripts/build-windows.ps1) desde PowerShell.
- **macOS.** Con Xcode Command Line Tools, ejecuta `sh scripts/build-macos.sh`.

[GitHub Actions](.github/workflows/release.yml) genera los tres paquetes al subir una etiqueta `vX.Y.Z`.

## Licencia

El código propio se distribuye bajo la [licencia MIT](LICENSE). Las dependencias y los materiales de terceros conservan sus licencias y derechos. [Avisos de escritorio](frontend/public/vendor/desktop-LICENSES.txt) · [Licencia de MEGAJS](frontend/streaming/vendor/megajs-LICENSE.txt)
