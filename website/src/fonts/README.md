# Fonts

Subsets of open fonts, so the site loads about 50 KB of type and nothing from another host.

| File | Source | License |
| --- | --- | --- |
| `inter.woff2` | [Inter](https://github.com/rsms/inter), `opsz=14`, weights 400 to 700, Latin | [OFL 1.1](OFL-Inter.txt) |
| `jetbrains-mono.woff2` | [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono), weights 400 to 700, Latin, box drawing, block elements and some shapes, without ligatures | [OFL 1.1](OFL-JetBrainsMono.txt) |
| `marks-cascadia.woff2` | [Cascadia Mono](https://github.com/microsoft/cascadia-code), renamed: `✓ ❯ ○ ◉ ◦ ↵ ⏎` and Braille | [OFL 1.1](OFL-Cascadia.txt) |
| `marks-dejavu.woff2` | [DejaVu Sans Mono](https://dejavu-fonts.github.io): `★ ☆ ✔ ✖ ✗` | [DejaVu license](https://dejavu-fonts.github.io/License.html) |

`og/` has static instances as TrueType, for the preview images that `src/pages/og` draws at build time.

The files were made with `fonttools varLib.instancer` and `pyftsubset`. A glyph in PTerm's output that no file has falls back to the font of the reader, which can break the grid. Add it to a subset, and to the `unicode-range` in `src/styles/site.css`.
