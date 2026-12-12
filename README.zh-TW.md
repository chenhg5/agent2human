<h1 align="center">agent2human</h1>
<p align="center"><b>讓你的 Agent 按規則與真人溝通。</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT 授權"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 以上"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · 繁體中文 · <a href="README.ja.md">日本語</a> · <a href="README.es.md">Español</a> · <a href="README.pt-BR.md">Português (BR)</a> · <a href="INSTALL.md">安裝指南</a></p>

Claude Code 和 Codex 都能起草訊息。但多個 Agent 一起工作時，可能有人選錯收件者、重複詢問同一件事，或替客戶起草「週四一定完成」。通訊錄、個人偏好與可檢查的規則，不適合只放在提示詞裡。

**a2h 是以 SQLite 為儲存基礎的 CLI，可在本機使用，也可透過加密連線使用遠端主機。** 它管理溝通規則、關係角色、訊息格式、聯絡人與個人偏好。Agent 寫訊息前用 `a2h brief get` 了解收件者，寫完後用 `a2h draft check` 依同一套策略檢查。a2h 本身不會發送訊息。

![a2h 工作台顯示 Dana Chen 與她的溝通規則](docs/images/ui-person-en.png)

## 安裝

**推薦：交給你的 Agent。** 複製以下文字，貼給 Claude Code、Codex 或其他 Agent：

```text
請閱讀 https://raw.githubusercontent.com/chenhg5/agent2human/main/INSTALL.md，依照說明在這台機器安裝 a2h 和相關 Skill。接著執行驗證步驟，告訴我結果。
```

**用 npx 安裝 Skill（需要 Node.js 22.20 或更新版本）：**

```sh
npx skills add chenhg5/agent2human
```

這會將 Skill 安裝到目前的專案，不會安裝 `a2h` 命令。Agent 第一次使用 Skill 時，若找不到 `a2h`，會先告知你，再依照 [INSTALL.md](INSTALL.md) 安裝。

**自行安裝：** [安裝指南](INSTALL.md)說明預先編譯的執行檔、`go install` 與從原始碼建置。

## a2h 擋下的一份草稿

Agent 要向執行長 Dana Chen 報告延誤：

```text
Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.
Should we move Friday's demo to next Monday?
Should I let Alex know?
Do you want me to update the schedule?
```

**退出碼 22，`blocked`。** 使用英文預設策略實際執行時，以下檢查未通過：

| 規則與來源 | 證據 | 建議 |
| --- | --- | --- |
| `no_commitment`<br>`global` | "definitely" | 移除未經本人確認的承諾；日期、價格與範圍可改說 "expected" 或 "planned"，並表示會再確認 |
| `boss_no_emoji`<br>`role:boss` | "🙂" | 移除表情符號（目前 1 個） |
| `knob:length.max_lines`<br>`contact:c_dana` | "Do you want me to update the schedule?" | 縮減至 3 行：結論、影響、請求（目前 4 行） |
| `one_core_ask`<br>`global` | "Should we move Friday's demo to next Monday?"<br>"Should I let Alex know?"<br>"Do you want me to update the schedule?" | 每則訊息最多 2 個問題（目前 3 個）；合併為一個核心請求，或留待後續詢問 |

修改後保留影響與一項請求：

```text
Dana, the payment API integration is delayed and Friday's demo may be affected.
We are still confirming whether Thursday is realistic.
I suggest moving the demo to next Monday. Does that work for you?
```

**退出碼 21，`unjudged`**：沒有設定判斷器時，程式檢查已通過，但語氣等判斷項目仍待審核。透過 `a2h draft judge` 記錄通過的答案，或由已設定的判斷器作答後，才可能得到 **退出碼 0，`ok`**。Dana 的簡報仍要求核准；Agent 應先以 `a2h approval request` 提交，等人做出決定，再自行發送並以 `a2h message log add` 記錄。

## 為什麼使用 a2h

### 依收件者調整寫法

可依姓名或角色查找 Dana 或 Alex。給執行長的延誤報告可以限定三行、不用表情符號；給同事的訊息則可多問幾個問題。Agent 每次撰寫前都會取得適用的偏好。

### 知道每項檢查從何而來

簡報會標出規則與風格設定的來源。程式檢查涵蓋長度、表情符號、問題數、密鑰與敏感資訊揭露，並提供規則 ID、草稿中的證據與修改建議。結構化草稿會先渲染成文字再接受內容檢查；訊息格式與卡片另有專門檢查。已設定的判斷器可審核語氣等項目，Agent 也可透過 `draft judge` 提交答案。

### 讓 Agent 能直接操作 CLI

a2h 遵循 [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide)：用 `schema` 探索命令，非終端環境下標準輸出提供 JSON，標準錯誤輸出提供錯誤；寫入前可用 `--dry-run` 預覽，並依退出碼決定下一步。CLI 不會互動式提問。

### 全團隊共用一份策略

本機模式的 SQLite 資料庫位於 `$A2H_HOME/a2h.db`（預設 `~/.a2h/a2h.db`）。也可以在一台可信任的機器上執行 `a2h serve`，讓其他 CLI 透過 `a2h remote connect` 配對；它們共用主機資料庫，請求與回應內容會加密，目前沒有離線快取。程式檢查不需要模型，已設定的判斷器則可能呼叫模型。策略套件可用 YAML 匯入匯出，`a2h backup create|restore` 可搬移或復原儲存的資料與頭像。詳見[遠端模式](docs/remote.md)與[備份](INSTALL.md#8-backup-and-moving-to-another-computer)。

### 找到人，發送後留下紀錄

a2h 不發送訊息；Agent 可用 API、CLI、在 WeChat 或 Lark 上操作電腦，或交由你發送。`a2h contact reach --to c_jordan --platform wechat` 告訴它應使用哪個帳號，以及何時不要打擾。發送後，`a2h message log add` 記錄收件者與內容，並標示檢查後改過文字、未檢查或缺少核准等情況。詳見[聯絡人](docs/contacts.md)與[訊息紀錄](docs/records.md)。

`a2h format` 定義結構化訊息並預覽 Lark/Slack 卡片；`a2h draft render` 產生已檢查的內容，不負責發送。使用者可用 `--identity` 暫時指定單則訊息的署名；`a2h voice correct` 記錄使用者如何改寫訊息，讓後續簡報反映其習慣。核准佇列應交由人做決定。

### 中文或英文

`a2h init --lang en` 載入英文預設策略，`a2h init` 載入中文策略。檢查結果與建議依策略語言（`en` 或 `zh`）顯示。這些 README 譯本不會增加 CLI 輸出語言。Locale 也是策略層：`en-US` 或 `zh-CN` 的稱呼方式由策略決定，而非單純翻譯。

## 五分鐘試用

以下示範會從原始碼建置。其他安裝方式請看[安裝](#安裝)。

以下步驟約需五分鐘，需 Go 1.26 以上、Git 和 Make，並使用暫存資料庫與虛構聯絡人。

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

查詢會找到 `c_dana`。簡報列出三行上限、不得使用表情符號與核准要求。用同一位聯絡人重現上面的兩份草稿：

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

要替 Agent 安裝，請參閱 [INSTALL.md](INSTALL.md)；更多範例見[五分鐘教學](docs/quickstart.md)與[範例](examples/README.md)。

## 運作方式

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

a2h 合併各層策略，產生附來源的簡報、檢查與核准指引。`draft check` 有四種結果；即使是 `ok`，若審核閘門要求核准，也必須先等人做決定：

| 退出碼 | 結果 | Agent 應做什麼 |
| --- | --- | --- |
| `0` | `ok` | 規則與語氣都已檢查。若需要核准，先取得核准，再自行發送並執行 `a2h message log add`。 |
| `20` | `revise` | 依建議修改並重新檢查。 |
| `21` | `unjudged` | 規則通過，語氣等仍待判斷；請 subagent 回答 `judge_prompt`，再執行 `a2h draft judge`。設定判斷器後，a2h 可直接詢問。 |
| `22` | `blocked` | 停止發送，先處理違反的必要規則。辱罵或貶低他人的內容一律被擋下。 |

## 命令

| 命令 | 用途 |
| --- | --- |
| `a2h init` | 建立資料庫並載入預設策略。 |
| `a2h policy validate\|apply\|export` | 驗證、載入或匯出策略套件。 |
| `a2h contact find\|get\|list` | 查找聯絡人和關係；`find --about` 推薦負責人，`find --account` 查詢帳號所屬者。 |
| `a2h group …` · `a2h attribute …` | 管理團隊與群組、成員角色及自訂屬性；群組可作為收件者。 |
| `a2h contact reach` · `a2h platform list` | 查詢平台帳號、勿擾時段與已知平台欄位。 |
| `a2h rule list\|get\|add\|update` · `a2h format list\|show` | 檢視與修改規則；查看訊息格式。 |
| `a2h brief get` | 產生收件者的策略簡報與訊息格式。 |
| `a2h draft check\|judge\|render` | 檢查草稿、記錄判斷答案，或渲染已檢查的訊息／卡片。 |
| `a2h approval request\|wait\|approve\|reject` | 請人審核通過檢查的草稿，並記錄決定。 |
| `a2h voice correct\|suggest` | 記錄使用者改稿，並根據習慣建議措辭。 |
| `a2h backup create\|restore` | 備份與復原本機或主機資料；遠端模式須在主機上復原。 |
| `a2h serve` · `a2h remote token create\|revoke` · `a2h remote connect\|status\|disconnect` | 啟動主機、配對用戶端、管理遠端存取。 |
| `a2h message log add\|list\|get\|prune` | 記錄並查看由其他方式送出的訊息。 |
| `a2h schema [command]` · `a2h version` | 探索命令或確認 CLI 版本。 |

參數與範例請看 [CLI 參考](docs/cli.md)和[策略套件格式](docs/policy.md)。

## 網頁工作台

本機執行 `a2h ui` 可開啟工作台；遠端模式請在主機上開啟。工作台包含聯絡人與群組、依來源整理的規則、訊息格式、草稿預覽、核准、判斷器與訊息紀錄，也可編輯聯絡人和規則。詳見[網頁介面指南](docs/ui.md)。

### 畫面預覽

**依來源整理的規則。** 可查看工作套件、語言、角色、標籤與個人規則。

![Dana Chen 的規則依來源分組](docs/images/ui-rules-en.png)

**試寫訊息。** 被擋下的詞會標示出來，並顯示規則與修改建議。

![標出證據與建議的草稿檢查畫面](docs/images/ui-try-en.png)

**核准。** 待處理草稿顯示需要審核的原因，以及 Agent 打算送出的文字。

![Dana Chen 待審核的草稿](docs/images/ui-approval-en.png)

**訊息格式。** 定義內容欄位後，可預覽飛書卡片。

![週報格式及飛書卡片預覽](docs/images/ui-format-en.png)

## 免責聲明

a2h 依 MIT 授權「按現況」提供，不附任何保證。你須對自己與 Agent 使用 a2h 的方式及送出的訊息負責：遵守適用法律與平台條款，尊重收件人的權利，包括隱私、同意、反垃圾訊息規定，以及在法規要求時揭露訊息由自動化工具或 AI 撰寫。不得將 a2h 用於違法或非法用途，包括詐欺、冒充、騷擾、垃圾訊息、欺騙性操縱，或在欠缺合法依據時蒐集個人資料。作者不對濫用負責。

## 授權

[MIT](LICENSE)
