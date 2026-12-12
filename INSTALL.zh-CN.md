# 给 Agent 安装 a2h

[English](INSTALL.md)

如果交给 Agent 安装，把这份文件给它，让它从头按步骤执行即可。

在 Agent 运行的机器上，用 POSIX shell（Linux、macOS 或 WSL）执行下面的命令；原生 Windows 请看第 2 步里的 PowerShell 函数。命令都不需要交互。请在同一个 shell 里做完全部步骤，这样导出的环境变量一直有效。

## 1. 检查前置条件

```sh
if command -v go >/dev/null 2>&1; then go version; else echo "Go is optional for the prebuilt binary"; fi
if command -v git >/dev/null 2>&1; then git --version; else echo "Git is optional for the prebuilt binary"; fi
if command -v make >/dev/null 2>&1; then make --version; fi
```

下载预编译二进制只需要 `curl`、`tar` 和 `sha256sum`（macOS 上是 `shasum`）。其他两种方式需要 Go 1.26 或更新版本；Git 用来获取 Skill 和示例，从源码构建还需要 Make。本地 CLI 不需要任何 API token。

## 2. 安装 CLI

三选一。

### 下载预编译二进制

每个 [GitHub Release](https://github.com/chenhg5/agent2human/releases) 都附有 Linux、macOS、Windows（amd64 和 arm64）的预编译二进制，以及一份 `checksums.txt`。下面的函数会按本机系统和架构选包、校验 SHA-256，再把 `a2h` 装到 `~/.local/bin`。安装包里还带有 `skills/` 和 `examples/`，所以函数会顺便设置 `A2H_SRC`，供第 5 步使用。Windows 请用下面的 PowerShell 函数。

```sh
a2h_install() {
  version=${A2H_VERSION:-v0.12.1}
  base=${A2H_BASE_URL:-https://github.com/chenhg5/agent2human/releases/download/$version}
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in linux|darwin) ;; *) echo "unsupported OS $os: download the .zip from the release page" >&2; return 1 ;; esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) echo "unsupported architecture $(uname -m)" >&2; return 1 ;;
  esac
  name="a2h_${version#v}_${os}_${arch}"
  dir=$(mktemp -d)
  curl -fsSL -o "$dir/$name.tar.gz" "$base/$name.tar.gz" || return 1
  curl -fsSL -o "$dir/checksums.txt" "$base/checksums.txt" || return 1
  grep " $name.tar.gz\$" "$dir/checksums.txt" > "$dir/sum.txt" || { echo "no checksum for $name.tar.gz" >&2; return 1; }
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$dir" && sha256sum -c sum.txt) || return 1
  else
    (cd "$dir" && shasum -a 256 -c sum.txt) || return 1
  fi
  tar -xzf "$dir/$name.tar.gz" -C "$dir" || return 1
  mkdir -p "$HOME/.local/bin"
  cp "$dir/$name/a2h" "$HOME/.local/bin/a2h" && chmod 0755 "$HOME/.local/bin/a2h" || return 1
  export PATH="$HOME/.local/bin:$PATH"
  export A2H_SRC="$dir/$name"
}
a2h_install && command -v a2h && a2h version --format json
```

校验那一行应该以 `OK` 结尾，`command -v` 应该指向 `~/.local/bin/a2h`，`a2h version` 应该显示发布的版本号。要装别的版本，设置 `A2H_VERSION` 即可。如果新开的 shell 里 `~/.local/bin` 不在 `PATH` 中，请把它加到 shell 的配置文件里。

### Windows（PowerShell）

在 PowerShell 5.1 及以上版本里做同样的事：按本机架构选包、校验 SHA-256，再把 `a2h.exe` 装到 `%LOCALAPPDATA%\Programs\a2h`。

```powershell
function a2h_install {
  $version = if ($env:A2H_VERSION) { $env:A2H_VERSION } else { "v0.12.1" }
  $base = if ($env:A2H_BASE_URL) { $env:A2H_BASE_URL } else { "https://github.com/chenhg5/agent2human/releases/download/$version" }
  $arch = switch ($env:PROCESSOR_ARCHITECTURE) { "AMD64" { "amd64" } "ARM64" { "arm64" } default { throw "unsupported architecture $env:PROCESSOR_ARCHITECTURE" } }
  $name = "a2h_$($version.TrimStart('v'))_windows_$arch"
  $dir = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
  New-Item -ItemType Directory -Path $dir | Out-Null
  Invoke-WebRequest -UseBasicParsing -Uri "$base/$name.zip" -OutFile "$dir\$name.zip"
  Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile "$dir\checksums.txt"
  $line = Select-String -Path "$dir\checksums.txt" -Pattern " $name.zip$" | Select-Object -First 1
  if (-not $line) { throw "no checksum for $name.zip" }
  $want = ($line.Line -split '\s+')[0]
  $got = (Get-FileHash -Algorithm SHA256 "$dir\$name.zip").Hash
  if ($got -ne $want) { throw "checksum mismatch for $name.zip" }
  "$name.zip: OK"
  Expand-Archive -Path "$dir\$name.zip" -DestinationPath $dir
  $bin = Join-Path $env:LOCALAPPDATA "Programs\a2h"
  New-Item -ItemType Directory -Force -Path $bin | Out-Null
  Copy-Item "$dir\$name\a2h.exe" "$bin\a2h.exe" -Force
  $env:Path = "$bin;$env:Path"
  $env:A2H_SRC = "$dir\$name"
  if (-not ([Environment]::GetEnvironmentVariable("Path", "User") -split ';' -contains $bin)) {
    "Add $bin to your user PATH for new shells:"
    "  [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ';$bin', 'User')"
  }
}
a2h_install; Get-Command a2h; a2h version --format json
```

校验后应该输出 `OK`，`Get-Command` 应该指向 `%LOCALAPPDATA%\Programs\a2h\a2h.exe`，`a2h version` 应该显示发布的版本号。如果这个目录还不在用户的 `PATH` 里，函数会打印把它加进去的命令。后面的步骤用的是 POSIX shell 写法；在 PowerShell 里，`a2h skills install`（第 4 步）和各条 `a2h` 命令照样能用。

### 用 Go 安装

```sh
export GOBIN="${GOBIN:-$(go env GOPATH | cut -d: -f1)/bin}"
go install github.com/chenhg5/agent2human/cmd/a2h@v0.12.1
export PATH="$GOBIN:$PATH"
command -v a2h
test -x "$GOBIN/a2h"
```

`command -v` 应该指向 `$GOBIN` 里的可执行文件。用这种方式安装某个已发布的版本时，`a2h version` 会显示模块的版本号（例如 `v0.12.1`）。

### 从源码构建

```sh
A2H_SRC_ROOT=$(mktemp -d)
export A2H_SRC="$A2H_SRC_ROOT/agent2human"
git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
(cd "$A2H_SRC" && make build)
export PATH="$A2H_SRC/bin:$PATH"
command -v a2h
test -x "$A2H_SRC/bin/a2h"
```

`command -v` 应该指向 `$A2H_SRC/bin/a2h`。用 Makefile 默认参数构建时，`a2h version` 会带上提交的短哈希。

## 3. 验证接口并初始化 SQLite

```sh
a2h version --format json
a2h schema
a2h schema draft check
```

三条命令都应该返回 `0`。`version` 给出 CLI、Go、SQLite 表结构和策略格式的版本；`schema` 以 JSON 输出整个命令树；`schema draft check` 输出这一条命令的接口。

用一个独立的数据目录来试合成示例，后面的步骤都沿用这个 `A2H_HOME`。

```sh
export A2H_HOME="$(mktemp -d)"
a2h init --format json
test -f "$A2H_HOME/a2h.db"
ls -ld "$A2H_HOME" "$A2H_HOME/a2h.db"
```

应该返回 `0`，结果里有数据库路径。不加 `--lang` 时载入中文默认策略，检查结果和修改建议都是中文。在 POSIX 文件系统上，目录权限应为 `drwx------`（0700），数据库为 `-rw-------`（0600）。

安装后若要让多台机器共用一台 a2h 中心机器，请看[远程模式设置](docs/remote.md)。

## 4. 安装 Skill

Skill 已经内置在 `a2h` 里。`a2h-communicate` 用来给人写消息；`a2h-setup` 用用户的聊天来填通讯录（见第 6 节）。`a2h skills install` 把两个 Skill 目录复制到 Agent 的 Skill 目录，并记下这个位置，以后 `a2h self-update`（第 7 节）会连同二进制一起更新它们。它只替换其中的 `a2h-communicate` 和 `a2h-setup` 两个目录，别的不动。按你使用的 Agent 执行对应的一行。

也可以先用 [npx skills](https://github.com/vercel-labs/skills) 安装 Skill（需要 Node.js 22.20 或更新版本）：

```sh
npx skills add chenhg5/agent2human
```

npx 默认装到当前项目（例如 Codex 用 `.agents/skills`）；加 `-g` 才装到用户目录。这一步不会安装 `a2h` 可执行文件。装好二进制后，运行 `a2h skills install --target <刚才的 Skill 目录>`（例如在该项目中用 `--target .agents/skills`；用户级安装可用 `--target claude` 或 `--target codex`）。它会用二进制内置的版本覆盖这两个 npx 安装的 a2h Skill，并记录目录，以后 `a2h self-update` 也会一起更新。

**Claude Code**

```sh
a2h skills install --target claude --format json
```

`"dir"` 应该是 `~/.claude/skills`，并且 `"recorded": true`。新开一个本地 Claude Code 会话后，就可以用 `/a2h-communicate` 和 `/a2h-setup` 调用。如果只想装在某个仓库里，在该仓库根目录下运行 `a2h skills install --target .claude/skills`。参见 [Claude Code 的 Skill 目录说明](https://code.claude.com/docs/en/skills#choose-where-skills-load)。

**Codex**

```sh
a2h skills install --target codex --format json
```

`"dir"` 应该是 `~/.agents/skills`。新开一个本地 Codex 会话后，用 `$a2h-communicate` 或 `$a2h-setup` 调用。如果只想装在某个仓库里，在该仓库根目录下用 `--target .agents/skills`。参见 [OpenAI 官方文档](https://learn.chatgpt.com/docs/build-skills#where-codex-loads-local-skills)。

然后检查：

```sh
a2h skills list --format json
```

每个目录都应该是 `"installed": true` 和 `"up_to_date": true`。

第 5 步要用到附带的示例。如果用的是 `go install`，需要另外获取仓库；下载二进制或从源码构建时，`A2H_SRC` 已经设置好了。

```sh
if [ -z "${A2H_SRC:-}" ]; then
  A2H_SRC_ROOT=$(mktemp -d)
  export A2H_SRC="$A2H_SRC_ROOT/agent2human"
  git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
fi
test -f "$A2H_SRC/examples/en/people.yaml"
```

## 5. 导入并验证示例

示例通讯录里只有虚构人物。使用第 3 步建好的临时数据库。

```sh
a2h policy validate --file "$A2H_SRC/examples/people.yaml" --format json
a2h policy apply --file "$A2H_SRC/examples/people.yaml" --format json
a2h contact find --query '张' --format json
a2h brief get --to c_zhang --format json
```

每条命令都应该返回 `0`：校验结果为 `"valid": true`，查找结果里有 `c_zhang`，简报里有三行上限和需要审批。

```sh
check_example() {
  expected=$1
  contact=$2
  example=$3
  rc=0
  a2h draft check --to "$contact" \
    --file "$A2H_SRC/examples/drafts/$example.json" --format json || rc=$?
  printf '%s: exit %s (expected %s)\n' "$example" "$rc" "$expected"
  test "$rc" -eq "$expected"
}
check_example 0 c_li pass &&
  check_example 20 c_zhang revise &&
  check_example 22 c_zhang blocked
```

三份草稿的结论应该分别是 `pass`（0）、`revise`（20）和 `blocked`（22）。函数里先接住预期的非零退出码，所以在开了 `set -e` 的脚本里也能用。参数错误等 CLI 错误使用其他退出码，并在 stderr 输出 JSON。完整的退出码见 [CLI 参考](docs/cli.md#exit-codes)。

## 6. 第一次使用：setup

上面的示例用的是临时数据库。正式使用时，从空的 `~/.a2h` 开始（取消 `A2H_HOME`，再 `a2h init`），让 agent 用用户自己的聊天来填通讯录。对 agent 说：

> 用我的飞书和 Slack 聊天帮我设置 a2h。

agent 会按 `a2h-setup` 这个 Skill 来做：先征得同意（会读什么、存什么，消息正文一律不存），用它已有的连接去读，执行 `a2h setup import`，只问 a2h 猜不出来的（一般两三轮以内），用 `a2h setup apply` 写入，再打开确认页；用户在页面上改掉猜错的，点「全部确认」。不用真实数据也可以先试一遍：

```sh
a2h setup import --file "$A2H_SRC/examples/setup/candidates.json" --dry-run --format json
```

应该返回 `10`（演练），输出里有 `"people": 22`、`"merged": 2`、`"guessed": 16`，以及 5 个问题。详见 [docs/setup.zh-CN.md](docs/setup.zh-CN.md)。

## 7. 更新

`a2h self-update` 是 v0.7.0 之后才有的。如果 `a2h self-update --help` 报错（v0.7.0 及更早），先按第 2 步重装一次，把 `A2H_VERSION` 设成新版本；之后就能自更新了。以前手工复制的 Skill 目录没有被记下来：对每个目录运行一次 `a2h skills install --target …`，自更新时才会跟着更新。

```sh
a2h self-update --check --format json
a2h self-update --format json
```

`--check` 只查最新的正式版（不含预发布），什么都不下载。`a2h self-update` 从这个版本下载本机对应的包，用同一发布里的 `checksums.txt` 校验 SHA-256，原地替换 `a2h` 可执行文件，再更新 `a2h skills install` 记下的 Skill 目录。应该看到 `"verified": true`、`"replaced": true`，`skills_updated` 里是那些目录。任何一步失败，旧的 `a2h` 都保持不动，错误里的 `retryable` 说明重试是否可能有用。已经是最新版时，它返回 `0` 并说明已是最新。`--version vX.Y.Z` 安装指定版本；比当前旧的版本还需要加 `--yes`。`--dry-run` 列出会做哪些事。

校验和只能防止下载损坏，不能证明发布者是谁。发布签名以后再做。

a2h 也会自己检查有没有新版本：最多一天一次，在后台、短超时，任何命令都不会等它；没网就安静跳过。有新版本时，`a2h version` 会显示 `latest` 和 `update_available`，`brief get`、`draft check`、`setup status` 每天一次在输出里带上 `notices: [{code: "update_available", current, latest, message}]`。Skill 会让 Agent 先征得用户同意再更新。设置 `A2H_NO_UPDATE_CHECK=1` 可以完全关掉检查。

Windows 上正在运行的 `a2h.exe` 不能被覆盖，所以它会先改名为 `a2h.exe.old`，下次启动 `a2h` 时删掉。

## 8. 备份和换电脑

一个文件就装下 a2h 记得的所有东西：联系人和群、规矩、消息格式、消息记录、检查记录、过目记录、口吻样本和改过的说法、判断器设置（只有存 key 的环境变量名，key 本身不在里面），以及头像。

```sh
a2h backup create --output ~/a2h-backup.tar.gz --format json
```

文件只有你自己能读（`0600`）。里面是数据库的一致快照（a2h 正在用也没关系）、`avatars` 目录，以及一份 `manifest.json`，写着 a2h 版本、schema、策略格式、时间和各类记录的数量。网页的登录状态和日志、更新缓存、已安装 skill 的列表属于这台电脑，不放进去。**备份里有消息和口吻样本：自己保管，不要发给任何人，也不要传到外面。**

在新电脑上先装好 a2h（第 2 步），然后恢复到一个空目录（不用先 `a2h init`）：

```sh
a2h backup restore --file ~/a2h-backup.tar.gz --dry-run --format json   # 先检查、对比；退出码 10
a2h backup restore --file ~/a2h-backup.tar.gz --yes --format json
```

恢复前会先检查：只能有 a2h 自己写的那些条目，每个文件都要和 manifest 里的校验和一致，大小在上限以内，数据库要通过 SQLite 的完整性检查。更新版本 a2h 做的备份会被拒绝（`backup_too_new`：先 `a2h self-update`）；旧版本做的照常恢复并升级。恢复会替换全部数据，所以要加 `--yes`；如果已经有数据，会先把它备份到 a2h 目录下的 `backups/`（输出里的 `auto_backup`；`a2h backup list` 能看到）。替换是一次完成的。网页开着也没关系，下一次请求就会读到恢复后的数据。恢复本身会记成一条策略版本（`a2h policy history`）。

只想搬规矩和人（能读能改的文本），用 `a2h policy export > policy.yaml` 和 `a2h policy apply --file policy.yaml`。网页通过它的接口也能做这些事，包括备份（见 docs/api.md 的「Backups and policy files」）。

## 常见问题

- **`a2h: command not found`。** 先运行 `command -v a2h`，然后在 Agent 的 shell 里重新执行第 2 步的 `PATH` 导出，再运行 `a2h version`。
- **数据库在哪里？** 运行 `printf '%s\n' "${A2H_HOME:-$HOME/.a2h}/a2h.db"`。不设置 `A2H_HOME` 时使用 `~/.a2h`；也可以把它设成一个固定、可写的目录。
- **权限。** 运行 `ls -l "${A2H_HOME:-$HOME/.a2h}/a2h.db"`。a2h 以仅属主可读写（0600）的权限创建和打开数据库，Agent 所用的系统用户需要能访问该目录和数据库。
- **已经初始化过。** `a2h init` 会返回 `already_initialized`（退出码 5）。想保留现有数据库、另起一个新的，执行下面的命令。`a2h init --force` 会删除当前数据库及其中的数据，只有确定要丢弃时才用。

```sh
export A2H_HOME="$(mktemp -d)"
a2h init --format json
test -f "$A2H_HOME/a2h.db"
```

应该返回 `0`，并得到一个载入了中文默认策略的新数据库。
