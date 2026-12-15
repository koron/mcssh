# koron/mcssh

[![PkgGoDev](https://pkg.go.dev/badge/github.com/koron/mcssh)](https://pkg.go.dev/github.com/koron/mcssh)
[![Actions/Go](https://github.com/koron/mcssh/actions/workflows/go.yml/badge.svg)](https://github.com/koron/mcssh/actions/workflows/go.yml)

mcsshはAIにSSHを通してリモートサーバー上でコマンドを実行させるためのMCPサーバーです。

**特徴:**

-   AIが読み取りやすい構造化されたコマンド出力
-   実行したコマンドとその出力は監査用にJSONLのログで記録
-   接続先は設定ファイルにアドレス、ユーザー、認証鍵情報の組として複数記述可能
-   ssh-agentを利用可能
    -   パスフレーズの付いた認証鍵を使うにはssh-agentが必須
-   [koron/ai-audit-ssh][ai-audit-ssh] と組み合わせることで、AIへ安全にsshアカウントを委譲可能

[ai-audit-ssh]:https://github.com/koron/ai-audit-ssh

## 使い方

### インストール・アップデート方法

```
go install github.com/koron/mcssh@latest
```

### 設定ファイル

以下のように設定ファイル `mcssh.json` を用意してください。
設定ファイルを置く場所は、通常はAIエージェントがMCPサーバーを起動するディレクトリです。

```json
{
    "hosts": {
        "<YOUR HOST#1 NAME>": {
            "addr": "<YOUR HOST#1 ADDRESS>",
            "user": "<USER NAME TO LOGIN>",
            "key": "<KEY SPEC>"
        },
        "<YOUR HOST#2 NAME>": {
            "addr": "<YOUR HOST#2 ADDRESS>",
            "user": "<USER NAME TO LOGIN>",
            "key": "<KEY SPEC>"
        }
    }
}
```

#### 認証鍵の指定方法

KEY SPEC には以下が指定できます。

-   秘密鍵ファイルのパス
-   公開鍵ファイルのパス
-   公開鍵の文字列

パスワードには対応していません。対応予定もありません。

公開鍵を指定した場合と、パスフレーズの付いた秘密鍵を指定した場合には、署名に ssh-agent を利用します。
Windows における ssh-agent には OS 付属のモノを利用します。
つまり名前付きパイプ `\\.\pipe\openssh-ssh-agent` にアクセスします。
UNIX環境では環境変数 `SSH_AUTH_SOCK` を参照します。

### MCPサーバーの登録

次に利用しているAIエージェント等へMCPサーバーとして登録してください。

OpenCode を例とすると、
 `~/.config/opencode/opencode.jsonc` (または `opencode.json`) に以下のように記述してください。

```jsonc
{
  "mcp": {
    "servers": {
      "mcssh": {
        "type": "local",
        "command": ["/home/USER/go/bin/mcssh"]
      }
    }
  }
}
```

この時 `command` には mcssh をインストールした先のフルパスを指定すると良いでしょう。

設定ファイルの場所を指定する場合には `-config` オプションが利用できます。例:

```jsonc
{
    // ...途中省略...
        "command": ["/home/USER/go/bin/mcssh", "-config", "/home/USER/.config/mcssh/mcssh.json"]
    // ...途中省略...
}
```

#### プロンプト例

-   mcssh で {ホスト名} に繋いでOSの種別を教えて
-   利用可能なコマンドが制限され、システムの変更ができないことを確認して
    ([ai-audit-ssh][ai-audit-ssh] 利用時)
-   /etc/ と /usr/local/etc/ 下を調査し、重大な問題がないか確認して

### 実行ログ (runlog)

AIが実行したコマンドはカレントディレクトリの `mcssh-runlog.jsonl` に保存されます。
起動オプション `-runlog {保存先のパス}` で実行ログの保存先を変えることができます。

ログの各エントリには以下の項目が含まれています。

| 名前          | 型        | 説明                                           |
|---------------|-----------|------------------------------------------------|
| `start_at`    | 文字列    | 開始時刻の文字列。RFC3339+ナノ秒               |
| `duration_ns` | 数値      | 実行所要時間                                   |
| `host`        | 文字列    | ホスト名                                       |
| `user`        | 文字列    | ユーザー名                                     |
| `addr`        | 文字列    | ホストのアドレス                               |
| `command`     | 文字列    | 実行したコマンド                               |
| `ok`          | ブール値  | コマンドの成否                                 |
| `stdout`      | 文字列    | コマンドの標準出力                             |
| `stderr`      | 文字列    | コマンドの標準エラー出力                       |
| `exit_status` | 数値      | コマンドの終了ステータス (エラー発生: -1)      |
| `signal`      | 文字列    | シグナルを受け取った場合、その内容             |
| `error`       | 文字列    | エラーが発生した場合、その内容                 |

## 詳細仕様

### MCPツール

mcsshでは以下のMCPツールを提供しています。

-   `run`: ホストでコマンドを実行する
-   `list_hosts`: 設定ファイルに記載された利用可能なホスト一覧を取得する

### 設定ファイルのスキーマ

-   `hosts` : オブジェクト - ホスト名→ホスト情報のマップオブジェクト
    -   `addr` : 文字列 - 接続先リモートサーバーのアドレス。
        書式は `ドメイン名またはIPアドレス[:ポート番号]`
    -   `user` : 文字列 - ログインユーザ名
    -   `key`  : 文字列 - 認証鍵情報(先述したKEY SPEC参照)
-   `default_host` : 文字列 - `run` でホスト名を省略した際に使うホスト

### 試用モード

mcsshには試用のために、
設定ファイルを作成せず接続先を1つに絞って起動するモードがあります。
そのモードで起動するには、以下の通り、2つの引数を指定します。

```
mcssh {接続情報} {認証鍵情報}
```

- 接続情報は通常の ssh と同じく `user@host[:port]` の書式です
- 認証鍵情報は先述の KEY SPEC です
