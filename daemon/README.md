# line-daemon

LINE の常駐デーモン（Go）。使う機能だけに絞った単一バイナリで、
MCP（Streamable HTTP、ステートレスな JSON 応答モード）を入口に
受信・読み取り・書き込み・プロファイル操作を提供する。
設計の正本は別途管理する設計文書（line-rewrite-design）であり、
本リポジトリはその実装側である。

## 構成（段階0時点）

- `gen/` — Thrift 定義（`api/line_restored.thrift`）から thriftgo で
  生成した Go 型。範囲内のメソッドだけを含む。
- `api/line_restored.thrift` — 参照実装（linejs の型定義）から復元した
  範囲内の Thrift 定義。
- `tools/gen_thrift.py` — 定義の復元に使った生成器（段階0の道具）。
- `rt/` — 往復確認ハーネス。thriftpy2 オラクルが作ったフィクスチャと
  バイト列に対し、生成型の組み立て→分解が双方向で一致することを
  確認する（段階0で全74構造体が一致）。
- `profilecheck/` — 現行 linejs プロファイル形式（ProfileFile v1）の
  読み書き互換の確認。

## 環境へのつなぎこみ（境界層）

中核に環境固有の値（接続先、バケット名、ID 類、資格情報の在りか）は
持ち込まない。実行基盤に触れる部分は境界層（`platform` モジュール、
段階1以降で実装）に隔離する。自分の環境で動かす場合は、境界層の
次の点を自分の環境に合わせて差し替える：

- Object Storage のエンドポイントと認証情報（S3 互換 API 経由）
- 署名者／認証情報の取得方法（既定は OCI のインスタンスプリンシパル）
- 索引化の起動の配線（既定は OCI Events → Functions）
- wake の送出先（既定は Cloudflare Queues の producer API）
- LINE プロファイルの置き場

汎用的な設定機構やインストーラは用意しない。
