<h1 align="center">agent2human</h1>
<p align="center"><b>実際の人と話すためのルールを Agent に。</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="最新リリース"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT ライセンス"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 以降"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · 日本語 · <a href="README.es.md">Español</a> · <a href="README.pt-BR.md">Português (BR)</a> · <a href="INSTALL.md">インストール</a></p>

Claude Code も Codex もメッセージの下書きを作れます。しかし複数の Agent が働くと、宛先を間違えたり、同じ質問を繰り返したり、顧客向けに「木曜日に必ず完了します」と書いたりします。共有の連絡先、相手ごとの好み、検証できるルールをプロンプトだけで管理するのは難しいものです。

**a2h は SQLite を使う CLI で、ローカルでも暗号化されたリモートハブ経由でも利用できます。** コミュニケーションのルール、関係性、メッセージ形式、連絡先、個人の好みを管理します。Agent は書く前に `a2h brief get` で相手への接し方を調べ、書いた後に `a2h draft check` で同じ方針に照らして確認します。a2h 自体はメッセージを送信しません。

![Dana Chen とコミュニケーションルールを表示する a2h ワークベンチ](docs/images/ui-person-en.png)

## インストール

**推奨：Agent に任せる。** 次の文を Claude Code、Codex、または別の Agent に貼り付けてください。

```text
https://raw.githubusercontent.com/chenhg5/agent2human/main/INSTALL.md を読み、手順に従ってこのマシンに a2h とそのスキルをインストールしてください。その後、検証手順を実行し、結果を教えてください。
```

**npx でスキルをインストール（Node.js 22.20 以降が必要）：**

```sh
npx skills add chenhg5/agent2human
```

スキルは現在のプロジェクトに入り、`a2h` コマンドは入りません。Agent が初めてスキルを使う際に `a2h` が見つからなければ、まずあなたに伝え、[INSTALL.md](INSTALL.md) に従ってインストールします。

**手動でインストール：** [INSTALL.md](INSTALL.md) にビルド済みバイナリ、`go install`、ソースからのビルドを記載しています。

## a2h が止める下書き

Agent が CEO の Dana Chen に遅延を報告します。

```text
Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.
Should we move Friday's demo to next Monday?
Should I let Alex know?
Do you want me to update the schedule?
```

**終了コード 22、`blocked`。** 英語のデフォルト方針で実行すると、次のチェックに失敗します。

| ルールと出所 | 根拠 | 修正案 |
| --- | --- | --- |
| `no_commitment`<br>`global` | "definitely" | 確認していない約束を削除する。日付、価格、範囲は "expected" や "planned" とし、確認する旨を伝える |
| `boss_no_emoji`<br>`role:boss` | "🙂" | 絵文字をすべて削除する（現在 1 個） |
| `knob:length.max_lines`<br>`contact:c_dana` | "Do you want me to update the schedule?" | 結論・影響・依頼の 3 行に縮める（現在 4 行） |
| `one_core_ask`<br>`global` | "Should we move Friday's demo to next Monday?"<br>"Should I let Alex know?"<br>"Do you want me to update the schedule?" | 1 通の質問は 2 つまで（現在 3 つ）。中心となる依頼にまとめるか、残りは後で聞く |

影響と依頼を一つだけ残した書き直しです。

```text
Dana, the payment API integration is delayed and Friday's demo may be affected.
We are still confirming whether Thursday is realistic.
I suggest moving the demo to next Monday. Does that work for you?
```

**終了コード 21、`unjudged`**：判定器が未設定なら、プログラムによるチェックは通っても、語調などの判断項目は未審査です。`a2h draft judge` で合格の回答を記録するか、設定済みの判定器が回答すると、**終了コード 0、`ok`** になり得ます。Dana 向けのブリーフには承認が必要とあるため、Agent は `a2h approval request` で申請し、人の判断を待ってから別の手段で送信し、`a2h message log add` で記録します。

## a2h を使う理由

### 相手に合わせて書く

Dana や Alex を名前や役割で探せます。CEO への遅延報告なら 3 行・絵文字なし、同僚への連絡なら質問を増やせる場合があります。Agent は書くたびに有効な好みを取得します。

### チェックの出所が分かる

ブリーフにはルールや文体設定の出所が示されます。プログラムによるチェックは長さ、絵文字、質問数、秘密情報、機微情報の開示を扱い、ルール ID、下書き中の根拠、修正案を返します。構造化された下書きは文字列にレンダリングして内容を検査し、メッセージ形式とカードには専用の検査もあります。語調などは設定済みの判定器で審査するか、Agent が `draft judge` で回答できます。

### Agent が操作しやすい CLI

a2h は [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide) に従います。`schema` でコマンドを調べ、端末以外では標準出力で JSON、標準エラー出力でエラーを受け取り、`--dry-run` で書き込みをプレビューし、終了コードで分岐できます。CLI は対話入力を求めません。

### チームで一つの方針を使う

ローカルモードの SQLite データベースは `$A2H_HOME/a2h.db`（既定では `~/.a2h/a2h.db`）にあります。信頼できる一台で `a2h serve` を動かし、ほかの CLI を `a2h remote connect` でペアリングすることもできます。クライアントはハブのデータベースを使い、要求と応答の本文は暗号化されます。現時点でオフラインキャッシュはありません。プログラムによるチェックにモデルは不要ですが、設定済みの判定器はモデルを呼び出す場合があります。YAML の方針パックを入出力でき、`a2h backup create|restore` で保存データとアバターを移動・復元できます。[リモートモード](docs/remote.md)と[バックアップ](INSTALL.md#8-backup-and-moving-to-another-computer)を参照してください。

### 相手を探し、送信後に記録する

a2h は送信しません。Agent が API や CLI、WeChat・Lark の画面操作などで送るか、あなたが送ります。`a2h contact reach --to c_jordan --platform wechat` は使うアカウントと連絡を避ける時間帯を示します。送信後は `a2h message log add` で宛先と内容を記録し、検査後の変更、未検査の送信、承認漏れを示します。[連絡先](docs/contacts.md)と[送信記録](docs/records.md)を参照してください。

`a2h format` で構造化メッセージを定義し、Lark/Slack カードをプレビューできます。`a2h draft render` は検査済みの内容を生成しますが送信はしません。利用者の指示で `--identity` を使い、1 通だけ署名を変更できます。`a2h voice correct` は利用者による書き直しを記録し、後のブリーフに話し方の傾向を反映します。承認キューは人の判断に使ってください。

### 英語と中国語

`a2h init --lang en` は英語、`a2h init` は中国語のデフォルト方針を読み込みます。検査結果と提案は方針の言語（`en` または `zh`）で表示されます。この README の翻訳によって CLI の出力言語が増えるわけではありません。`en-US` や `zh-CN` での呼びかけ方も、単なる翻訳ではなく locale の方針レイヤーで扱います。

## 5 分で試す

ここではソースからビルドします。ほかの導入方法は[インストール](#インストール)をご覧ください。

以下は約 5 分の手順です。Go 1.26 以降、Git、Make が必要で、一時データベースと架空の連絡先を使います。

```sh
git clone https://github.com/chenhg5/agent2human.git
cd agent2human
make build
export PATH="$PWD/bin:$PATH"
export A2H_HOME="$(mktemp -d)"

a2h init --lang en
a2h policy apply --file examples/en/people.yaml
a2h contact find --query Dana
a2h brief get --to c_dana
```

検索結果には `c_dana` が含まれます。ブリーフには 3 行の上限、絵文字の禁止、承認要件が示されます。同じ連絡先で上の二つの下書きを試せます。

```sh
cat > "$A2H_HOME/before.json" <<'JSON'
{"text":"Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.\nShould we move Friday's demo to next Monday?\nShould I let Alex know?\nDo you want me to update the schedule?"}
JSON
cat > "$A2H_HOME/after.json" <<'JSON'
{"text":"Dana, the payment API integration is delayed and Friday's demo may be affected.\nWe are still confirming whether Thursday is realistic.\nI suggest moving the demo to next Monday. Does that work for you?"}
JSON

rc=0
a2h draft check --to c_dana --file "$A2H_HOME/before.json" --format json || rc=$?
test "$rc" -eq 22
rc=0
a2h draft check --to c_dana --file "$A2H_HOME/after.json" --format json || rc=$?
test "$rc" -eq 21
```

Agent 向けのインストールは [INSTALL.md](INSTALL.md)、ほかの実行例は[5 分ガイド](docs/quickstart.md)と[サンプル](examples/README.md)を参照してください。

## 仕組み

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

a2h は適用される方針をまとめ、出所付きのブリーフ、チェック、承認ガイダンスを作ります。`draft check` の結果は次の四つです。`ok` でもゲートが承認を要求する場合は人の判断を待ちます。

| 終了コード | 結果 | Agent の次の行動 |
| --- | --- | --- |
| `0` | `ok` | ルールと語調のチェックが完了。必要なら承認を得てから別の手段で送信し、`a2h message log add` を実行する。 |
| `20` | `revise` | 提案に従って修正し、再チェックする。 |
| `21` | `unjudged` | ルールは通過したが判断項目は未審査。subagent に `judge_prompt` を渡し、`a2h draft judge` を実行する。判定器を設定していれば a2h が直接問い合わせる。 |
| `22` | `blocked` | 送信を止め、必須ルール違反を解消する。侮辱や中傷は常にブロックされる。 |

## コマンド

| コマンド | 用途 |
| --- | --- |
| `a2h init` | データベースを作成し、デフォルト方針を読み込む。 |
| `a2h policy validate\|apply\|export` | 方針パックを検証・適用・書き出しする。 |
| `a2h contact find\|get\|list` | 連絡先と関係を探す。`find --about` は担当者、`find --account` はアカウントの所有者を探す。 |
| `a2h group …` · `a2h attribute …` | チームやチャット、参加者の役割、独自属性を管理する。チャットも宛先にできる。 |
| `a2h contact reach` · `a2h platform list` | プラットフォームのアカウント、静かな時間帯、利用可能な項目を調べる。 |
| `a2h rule list\|get\|add\|update` · `a2h format list\|show` | ルールの表示・編集と、メッセージ形式の表示。 |
| `a2h brief get` | 宛先に適用される方針とメッセージ形式を取得する。 |
| `a2h draft check\|judge\|render` | 下書きを確認し、判断を記録し、確認済みメッセージやカードを生成する。 |
| `a2h approval request\|wait\|approve\|reject` | 合格した下書きを人に確認してもらい、判断を記録する。 |
| `a2h voice correct\|suggest` | 利用者の書き直しを記録し、傾向から表現を提案する。 |
| `a2h backup create\|restore` | ローカルまたはハブのデータをバックアップ・復元する。リモート利用時の復元はハブ上で行う。 |
| `a2h serve` · `a2h remote token create\|revoke` · `a2h remote connect\|status\|disconnect` | ハブの起動、クライアントのペアリング、アクセス管理。 |
| `a2h message log add\|list\|get\|prune` | 別の手段で送ったメッセージを記録・確認する。 |
| `a2h schema [command]` · `a2h version` | コマンドや CLI のバージョンを確認する。 |

引数と例は [CLI リファレンス](docs/cli.md)と[方針パック形式](docs/policy.md)にあります。

## Web ワークベンチ

ローカルでは `a2h ui` で開き、リモートモードではハブ上で開きます。連絡先、チャット、出所別のルール、メッセージ形式、下書きのプレビュー、承認、判定器、送信記録を確認でき、連絡先とルールを編集できます。[Web インターフェースガイド](docs/ui.md)を参照してください。

### 画面

**出所別ルール。** 仕事用パック、言語、役割、タグ、本人のルールを確認できます。

![出所別に表示された Dana Chen のルール](docs/images/ui-rules-en.png)

**メッセージを試す。** ブロックされた語句と対応するルール、修正案を表示します。

![根拠と提案が強調されたブロック済みの下書き](docs/images/ui-try-en.png)

**承認。** 待機中の下書きには理由と Agent が送る予定の内容が表示されます。

![Dana Chen 宛ての承認待ち下書き](docs/images/ui-approval-en.png)

**メッセージ形式。** 項目を定義し、Lark カードとしてプレビューできます。

![週次レポート形式と Lark カードのプレビュー](docs/images/ui-format-en.png)

## 免責事項

a2h は MIT ライセンスの下で「現状のまま」提供され、保証はありません。ご自身と Agent による利用、および送信するメッセージについては利用者が責任を負います。適用法令とプラットフォームの利用規約を守り、相手のプライバシー、同意、迷惑メッセージに関する権利、必要な場合の自動化・AI 作成メッセージの開示義務を尊重してください。詐欺、なりすまし、嫌がらせ、スパム、欺瞞的な誘導、適法な根拠のない個人情報の収集など、違法・不法な目的には使用しないでください。作者は不正利用について責任を負いません。

## ライセンス

[MIT](LICENSE)
