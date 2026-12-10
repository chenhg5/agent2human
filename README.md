# a2h — agent to human

[中文](README.zh-CN.md)

a2h tells an AI agent **how to talk to a specific person in a specific situation**, and checks the agent's draft before it goes out.

It keeps a local communication policy — principles, roles, contacts with their identities on different platforms, scenarios and rules — in a single SQLite file. An agent asks for a brief (`a2h brief get`) before it writes, and runs the checks (`a2h draft check`) after. Every item in a brief says where it came from.

> **Status: M0, in progress.** Working today: `a2h init` (with a default policy pack), `a2h policy validate|apply|export`, `a2h version`, `a2h schema`, contacts and identities (`a2h contact add|get|list|find|update|delete|link|unlink|merge`), `a2h role|scenario|rule list|get`, `a2h brief get`, `a2h draft check`, and the agent skill in `skills/a2h-communicate`. M0 has no server, web UI, model-based review or sending.

## Install

Requires Go 1.26 or newer.

```sh
go install github.com/chenhg5/agent2human/cmd/a2h@latest
# or, from a checkout:
make build   # writes bin/a2h
```

## Quick start (5 minutes)

```sh
make build && export PATH=$PWD/bin:$PATH     # or go install ./cmd/a2h
export A2H_HOME=$(mktemp -d)                 # try it in a scratch home (default ~/.a2h)

a2h init                                     # default roles, scenarios and rules
a2h policy apply --file examples/people.yaml # synthetic people: 张总, 王经理, 李工, 小陈, 刘总

a2h contact find --query 张                  # → c_zhang (never guess ids)
a2h brief get --to c_zhang --scenario bad_news
#   how to write to 张总 about bad news: tone, ≤3 lines, no emoji, must/should rules,
#   template, the checks that will run, and that he must approve first

a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json
echo $?                                      # 22: blocked, it promises 「一定」; see evidence and suggestions
a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json   # 0
```

More in [examples/README.md](examples/README.md). For agents, install the skill in [skills/a2h-communicate](skills/a2h-communicate/SKILL.md): it teaches find → brief → draft → check → hand over.

Useful anytime: `a2h --help`, `a2h <noun> --help`, `a2h schema`.

## Built for agents

a2h follows [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide):

- noun-verb commands with long flags only;
- JSON on stdout when not attached to a terminal (`--format auto|json|text`);
- errors as JSON on stderr: `{error, message, suggestion, retryable, input}`;
- fixed exit codes (see [docs/cli.md](docs/cli.md));
- `--dry-run` on every command that writes (exit 10, structured diff);
- `a2h schema [command]` to discover the interface;
- never prompts and never reads stdin unless told to.

## Data

Policy packs are described in [docs/policy.md](docs/policy.md).

Everything lives in `$A2H_HOME` (default `~/.a2h`): `a2h.db` is the database. Schema changes are numbered migrations embedded in the binary.

The repository is public: examples and test data use made-up people only.

## Development

See [AGENTS.md](AGENTS.md).

## License

MIT
