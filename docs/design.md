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

### miniaudio は高レベルAPIを基本とし、crossal 専用実装は最小限に

- ネイティブバックエンドは **miniaudio の高レベルAPI（Engine / Sound /
  SoundGroup / Listener）を基本**に組む。crossal に専用のレンダラや DSP を
  増やすのは極力避ける
- miniaudio 本体（C）にあるのに Go ラッパーに無い機能は、**ラッパー側に
  追加する**（2026-11-29 実施済み: コールバック基盤、Node 基底操作、
  Biquad / フィルタ群 / Delay / Splitter / DataSource の組み込みノード）
- **miniaudio 本体に無い機能が必要になって初めて**、crossal にネイティブ
  実装を追加する（現時点の該当候補: Convolver、DynamicsCompressor、
  任意係数の IIRFilter）

### バックエンド選択はビルドタグ

| ターゲット | バックエンド | 実体 |
|---|---|---|
| `js && wasm` | wasmal | ブラウザの Web Audio API |
| それ以外（Windows/macOS/Linux） | miniaudio | miniaudio Engine（高レベルAPI） |

## ネイティブバックエンドの方式

AudioContext を miniaudio の **Engine** に対応させ、ノードは Engine の
仕組みへ写す。出力デバイスも Engine が所有する。

- **ソース**（Oscillator / BufferSource）≙ **Sound**（データソース駆動）
  - BufferSource はデコード済みバッファをラッパーの AudioBuffer
    （ma_audio_buffer）に載せてデータソースにする
  - Oscillator は波形テーブル（4096 フレームに128周期）をループ再生する
    Sound で表し、周波数は Pitch で追随させる
    （発振器そのものは miniaudio に無いが、データソースは高レベルAPIの範囲）
- **Gain** はパス上の GainNode の積をソースの Sound の Volume へ
  折り畳む（SoundGroup は使わない）
- **StereoPanner / Panner / Listener** ≙ Engine の空間化
  - Sound の Pan / Position / Direction / Cone / 距離減衰、Engine 側の
    リスナー設定を使い、ドップラーは Velocity で表す
- **Biquad / Delay** ≙ Go ラッパーの組み込みノード
  （BiquadNode、フィルタノード群、DelayNode）を Engine のノードグラフへ
  挿入する（デフォルト接続を外した Sound をノード経由で endpoint へ繋ぐ）
- **AudioParam のオートメーション**（イベント列と曲線の評価）は crossal 側で
  保持し、Engine のプロセスコールバック（EngineProcessProc）から
  ブロック単位で対象の値へ適用する。これは DSP ではなく値の適用であり、
  crossal 専用実装の最小限に収める
- CurrentTime は Engine の TimeInPCMFrames / サンプルレートで進める
- DecodeAudioData は miniaudio の Decoder（メモリ入力）で実装する
- Phase 1 で作った自前レンダラ（プル型・128 フレーム量子）は Phase 2 で
  廃止した。既存サンプルは crossal の公開 API が不変のため、そのまま動作する
- 終了通知: 自然終了は Sound の end callback（ラッパーに追加）、予約停止は
  end callback が発火しないためプロセスコールバック側で時刻を見て配送する

### Phase 2 時点の制限

- チェーン解決は各ノードの最初の接続だけをたどる（ファンアウトは未対応）
- BufferSource のループは全体ループのみ（LoopStart / LoopEnd は未反映）
- Delay の delayTime 変更はノード再生成で追随する（再生成時に一瞬途切れる）
- StereoPanner のパンの法則は miniaudio 側のものに従う
- Biquad の係数は RBJ クックブックで crossal 側が計算して BiquadNode へ
  設定する（パラメータ変換であり DSP 実装ではない）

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
- **Phase 2（完了）**: ネイティブバックエンドを Engine ベースへ移行した
  （Sound へのマッピング、空間化、Biquad / Delay の組み込みノード挿入、
  オートメーションのブロック適用、自前レンダラの廃止）。
  あわせて Go ラッパーへ Sound の Node 取得・終了コールバック・
  空間化セッター群・AudioBuffer を追加した
- **Phase 2 補足（ピッチの滑らかさ）**: ブラウザは a-rate パラメータを
  サンプル単位で評価するためグライドが滑らかだが、Engine はブロック
  単位の適用になる。対策として Engine の PeriodSizeInFrames を 128
  （Web Audio のレンダークォンタム）に設定し、ピッチ適用に時定数
  4 ms のスルー平滑化を入れた（ステップ応答は ~20 ms で着地する）
- **Phase 2 補足（ゲインの滑らかさ）**: ゲインもブロック単位の適用では
  トレモロ等が階段状になる。Engine 標準の音量スムージング
  （defaultVolumeSmoothTimeInPCMFrames = 512、約 10 ms）を有効化し、
  音量変化をエンジン内部でサンプル単位にランプさせるようにした
- **Phase 3（一部完了）**: DynamicsCompressor は crossal ネイティブ
  実装済み（2026-11-29）。ラッパーに汎用の ProcessNode（Go
  コールバックで処理するカスタムノード）を追加し、その上で
  Web Audio の静的曲線＋attack/release の DSP を動かす。
  Convolver / IIRFilter は未着手（必要になったら）

## 依存

- `github.com/mokiat/wasmal`（WASM バックエンド、MIT）
- `github.com/nobonobo/miniaudio`（ネイティブバックエンド）
- 開発中は go.mod の replace で兄弟ディレクトリ（`../wasmal`、`../miniaudio`）を参照する
