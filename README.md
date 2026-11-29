# crossal

A single Web Audio style API for audio engines on macOS, Linux,
Windows and WASM.

The API mirrors [wasmal](https://github.com/mokiat/wasmal) (the
W3C Web Audio API 1.1 in Go), so the same user code runs
everywhere: on WASM the calls are delegated to the browser
through wasmal, and on native platforms they are served by a Go
renderer backed by [miniaudio](https://github.com/nobonobo/miniaudio).

See [docs/design.md](docs/design.md) for the design and the
implementation phases.
