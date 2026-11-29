// Package utils collects small helpers that sit outside the
// Web Audio API surface crossal mirrors. LoadAsset is the
// common asset-loading API: natively it reads from the local
// file system, on the web it fetches over HTTP. The package
// also hosts the playback glue the examples are built on
// (Wait, OnPlay, Monitor, KeepAlive). The JavaScript promise
// helpers (AwaitJS, FetchBytes) are only available on
// js/wasm builds.
package utils
