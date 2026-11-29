# crossal 設計

## 目的

miniaudio（ネイティブ）と wasmal（WASM）を使って、**同じ API** で
macOS / Linux / Windows / WASM のオーディオエンジンを利用可能にする。

- API の見た目は wasmal（= Web Audio API 1.1 の Go バインディング）に合わせる
- 利用側コードは `github.com/nobonobo/crossal` だけを import し、環境で書き換えない

## 方針

### wasmal は改良しない

- wasmal には手を入れない（フォークもしない）。WASM バックエンドは crossal 側の
  アダプタで wasmal を包む
- wasmal のインターフェースは非公開の `object` を埋め込んでいるため、他パッケージの型は
  wasmal のインターフェースを直接は実装できない。よって crossal は **独自の
  インターフェース定義**（wasmal と同一のメソッドセット、`object` 埋め込みなし）を持つ

### miniaudio の改良は可

- 必要なものがあれば miniaudio リポジトリ側の改良も行う
- ただし現行計画では改良なしで足りる（後述）。コールバック基盤
  （DeviceDataProc / EngineProcessProc、2026-11-29 に miniaudio へ実装済み）を土台にする

### バックエンド選択はビルドタグ

| ターゲット | バックエンド | 実体 |
|---|---|---|
| `js && wasm` | wasmal | ブラウザの Web Audio API |
| それ以外（Windows/macOS/Linux） | miniaudio | 自前レンダラ＋miniaudio のデバイス出力 |

## ネイティブバックエンドの方式

miniaudio の Go ラッパーが公開するノードグラフは汎用 Node のみで、
個別ノードやカスタムノード vtable の API が無い。そこで:

- **ノードグラフと DSP は Go で実装する**（プル型レンダラ）
  - 出力は miniaudio の Engine プロセスコールバック（または Device のデータコールバック）
    から引かれ、128 フレーム量子でグラフを評価する（Web Audio の render quantum と一致）
  - AudioParam のオートメーションも量子境界で評価する
- この方式なら意味論（合算・チャンネル規則・オートメーション曲線）を Web Audio に
  寄せやすく、ハードウェアなしでも単体テストできる
- DecodeAudioData は miniaudio の Decoder（メモリ入力）で実装する
- CurrentTime はレンダ済みフレーム数 / サンプルレートで進める

## API 互換の要点

- 型名・メソッド名・シグネチャは wasmal と同一にする
  （例: `NewAudioContext(AudioContextOptions) AudioContext`、`CreateGain() GainNode`、
  `ConnectToNode` / `ConnectToParam`、`Promise[T]` と `CleanupFunc`）
- enum は文字列型で同一の定数値（OscillatorType、BiquadFilterType、PanningModelType、
  DistanceModelType、AudioContextState、AudioContextLatencyCategory）
- wasmal が未実装のもの（Analyser、WaveShaper、OfflineAudioContext 等）は
  crossal でも対象外。wasmal の実装範囲がそのまま上限になる

## フェーズ

- **Phase 0（完了）**: API 定義一式、WASM アダプタ（全ノード委譲）、
  ネイティブ骨格（コンテキストのライフサイクル、AudioBuffer、AudioParam の
  値とイベント保持、ノードの接続記録）
- **Phase 1（完了）**: ネイティブのレンダラを通し、Gain / Oscillator / BufferSource /
  Destination を実音声化。AudioParam オートメーション評価。DecodeAudioData。
  出力は miniaudio Device のデータコールバックからプルする。
  examples/basic（MP3 再生サンプル）で実再生を確認済み。
  残りのノード（Biquad 等）は現在パススルー
- **Phase 2**: Biquad / Delay / StereoPanner / Panner + Listener
- **Phase 3**: Convolver / DynamicsCompressor / IIRFilter

## 依存

- `github.com/mokiat/wasmal`（WASM バックエンド、MIT）
- `github.com/nobonobo/miniaudio`（ネイティブバックエンド）
- 開発中は go.mod の replace で兄弟ディレクトリ（`../wasmal`、`../miniaudio`）を参照する
