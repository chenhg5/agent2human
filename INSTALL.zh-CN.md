# 给 Agent 安装 a2h

[English](INSTALL.md)

在 Agent 运行的机器上，用 POSIX shell（Linux、macOS 或 WSL）执行下面的命令。命令都不需要交互。请在同一个 shell 里做完全部步骤，这样导出的环境变量一直有效。

## 1. 检查前置条件

```sh
go version
git --version
if command -v make >/dev/null 2>&1; then make --version; fi
```

下载预编译二进制只需要 `curl`、`tar` 和 `sha256sum`（macOS 上是 `shasum`）。其他两种方式需要 Go 1.26 或更新版本；Git 用来获取 Skill 和示例，从源码构建还需要 Make。本地 CLI 不需要任何 API token。

## 2. 安装 CLI

三选一。

### 下载预编译二进制

每个 [GitHub Release](https://github.com/chenhg5/agent2human/releases) 都附有 Linux、macOS、Windows（amd64 和 arm64）的预编译二进制，以及一份 `checksums.txt`。下面的函数会按本机系统和架构选包、校验 SHA-256，再把 `a2h` 装到 `~/.local/bin`。安装包里还带有 `skills/` 和 `examples/`，所以函数会顺便设置 `A2H_SRC`，供第 4、5 步使用。Windows 请直接从 Release 页面下载 `.zip`。

```sh
a2h_install() {
  version=${A2H_VERSION:-v0.6.0}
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

### 用 Go 安装

```sh
export GOBIN="${GOBIN:-$(go env GOPATH | cut -d: -f1)/bin}"
go install github.com/chenhg5/agent2human/cmd/a2h@latest
export PATH="$GOBIN:$PATH"
command -v a2h
test -x "$GOBIN/a2h"
```

`command -v` 应该指向 `$GOBIN` 里的可执行文件。用这种方式安装某个已发布的版本时，`a2h version` 会显示模块的版本号（例如 `v0.6.0`）。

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

## 4. 安装 Skill

如果用的是 `go install`，需要另外获取仓库里的 Skill 和示例；下载二进制或从源码构建时，`A2H_SRC` 已经设置好了。

```sh
if [ -z "${A2H_SRC:-}" ]; then
  A2H_SRC_ROOT=$(mktemp -d)
  export A2H_SRC="$A2H_SRC_ROOT/agent2human"
  git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
fi
test -f "$A2H_SRC/skills/a2h-communicate/SKILL.md" && test -f "$A2H_SRC/skills/a2h-setup/SKILL.md"
```

应该返回 `0`，两个 Skill 都在。`a2h-communicate` 用来给人写消息；`a2h-setup` 用用户的聊天来填通讯录（见第 6 节）。按你使用的 Agent 执行对应的命令，把整个 Skill 目录装到当前用户的 Skill 目录里。

**Claude Code**

```sh
for s in a2h-communicate a2h-setup; do
  mkdir -p "$HOME/.claude/skills/$s"
  cp -R "$A2H_SRC/skills/$s/." "$HOME/.claude/skills/$s/"
  cmp "$A2H_SRC/skills/$s/SKILL.md" "$HOME/.claude/skills/$s/SKILL.md"
done
```

`cmp` 应该返回 `0` 且没有输出。新开一个本地 Claude Code 会话后，就可以用 `/a2h-communicate` 和 `/a2h-setup` 调用。如果只想装在某个仓库里，改用该仓库根目录下的 `.claude/skills/a2h-communicate/`。参见 [Claude Code 的 Skill 目录说明](https://code.claude.com/docs/en/skills#choose-where-skills-load)。

**Codex**

```sh
for s in a2h-communicate a2h-setup; do
  mkdir -p "$HOME/.agents/skills/$s"
  cp -R "$A2H_SRC/skills/$s/." "$HOME/.agents/skills/$s/"
  cmp "$A2H_SRC/skills/$s/SKILL.md" "$HOME/.agents/skills/$s/SKILL.md"
done
```

`cmp` 应该返回 `0` 且没有输出。新开一个本地 Codex 会话后，用 `$a2h-communicate` 或 `$a2h-setup` 调用。如果只想装在某个仓库里，改用该仓库根目录下的 `.agents/skills/a2h-communicate/`。参见 [OpenAI 官方文档](https://learn.chatgpt.com/docs/build-skills#where-codex-loads-local-skills)。

## 5. 导入并验证示例

示例通讯录里只有虚构人物。使用第 3 步建好的临时数据库。

```sh
a2h policy validate --file "$A2H_SRC/examples/people.yaml" --format json
a2h policy apply --file "$A2H_SRC/examples/people.yaml" --format json
a2h contact find --query '张' --format json
a2h brief get --to c_zhang --scenario bad_news --format json
```

每条命令都应该返回 `0`：校验结果为 `"valid": true`，查找结果里有 `c_zhang`，简报里有三行上限和需要审批。

```sh
check_example() {
  expected=$1
  contact=$2
  scenario=$3
  example=$4
  rc=0
  a2h draft check --to "$contact" --scenario "$scenario" \
    --file "$A2H_SRC/examples/drafts/$example.json" --format json || rc=$?
  printf '%s: exit %s (expected %s)\n' "$example" "$rc" "$expected"
  test "$rc" -eq "$expected"
}
check_example 0 c_li ask_info pass &&
  check_example 20 c_zhang status_update revise &&
  check_example 22 c_zhang bad_news blocked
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
