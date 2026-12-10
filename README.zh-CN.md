# a2h — agent to human

[English](README.md)

a2h 告诉 AI Agent：**在某个场景下，该怎么和某个具体的人沟通**，并在发出前检查 Agent 写的草稿。

它把本地的沟通策略——原则、角色、联系人及其在各平台的身份、场景、规则——存在一个 SQLite 文件里。Agent 写之前用 `a2h brief get` 拿简报，写完用 `a2h draft check` 做检查。简报里的每一项都注明来源。

> **状态：M0 开发中。** 目前可用：`a2h init`（含默认策略包）、`a2h policy validate|apply|export`、`a2h version`、`a2h schema`、联系人与身份（`a2h contact add|get|list|find|update|delete|link|unlink|merge`）、`a2h role|scenario|rule list|get`、`a2h brief get`、`a2h draft check`。M0 后续会加入：给 Agent 用的 Skill。M0 不做服务端、网页、模型评分和发送。

## 安装

需要 Go 1.26 或更新版本。

```sh
go install github.com/chenhg5/agent2human/cmd/a2h@latest
# 或者在仓库里：
make build   # 生成 bin/a2h
```

## 快速开始

```sh
a2h init              # 创建 ~/.a2h/a2h.db（设置 A2H_HOME 可换目录）
a2h init --dry-run    # 预览 init 会做什么，退出码 10
a2h policy export > policy.yaml          # 把默认策略导出成可编辑的策略包
a2h policy apply --file policy.yaml --dry-run
a2h contact add --id c_zhang --name 张总 --role boss --identity phone:+8613800000000
a2h contact find --role manager          # 老板也算上级
a2h brief get --to c_zhang --scenario bad_news   # 给张总汇报坏消息该怎么写
a2h draft check --to c_zhang --scenario bad_news --file draft.json   # 退出码 0 通过、20 需修改、22 被拦截
a2h schema            # 以 JSON 输出所有命令、参数和退出码
a2h --help
```

## 为 Agent 设计

a2h 遵循 [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide)：

- 名词-动词结构，只用长 flag；
- 非终端时 stdout 输出 JSON（`--format auto|json|text`）；
- 错误以 JSON 写到 stderr：`{error, message, suggestion, retryable, input}`；
- 退出码固定（见 [docs/cli.md](docs/cli.md)）；
- 所有写操作支持 `--dry-run`（退出码 10，输出结构化 diff）；
- 用 `a2h schema [command]` 查看接口；
- 从不交互提问，除非明确要求，否则不读 stdin。

## 数据

策略包格式见 [docs/policy.md](docs/policy.md)。

所有数据在 `$A2H_HOME`（默认 `~/.a2h`）下，数据库文件为 `a2h.db`。表结构变更是内嵌在二进制里、带编号的迁移脚本。

仓库是公开的：示例和测试数据只用虚构人物。

## 开发

见 [AGENTS.md](AGENTS.md)。

## 许可

MIT
