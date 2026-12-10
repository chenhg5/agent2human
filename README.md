# a2h — agent to human

[中文](README.zh-CN.md)

a2h tells an AI agent **how to talk to a specific person in a specific situation**, and checks the agent's draft before it goes out.

It keeps a local communication policy — principles, roles, contacts with their identities on different platforms, scenarios and rules — in a single SQLite file. An agent asks for a brief (`a2h brief get`) before it writes, and runs the checks (`a2h draft check`) after. Every item in a brief says where it came from.

> **Status: M0, in progress.** Working today: `a2h init` (with a default policy pack), `a2h policy validate|apply|export`, `a2h version`, `a2h schema`, contacts and identities (`a2h contact add|get|list|find|update|delete|link|unlink|merge`), `a2h role|scenario|rule list|get`, `a2h brief get`, `a2h draft check`. Coming in M0: the agent skill. M0 has no server, web UI, model-based review or sending.

## Install

Requires Go 1.26 or newer.

```sh
go install github.com/chenhg5/agent2human/cmd/a2h@latest
# or, from a checkout:
make build   # writes bin/a2h
```

## Quick start

```sh
a2h init              # creates ~/.a2h/a2h.db (set A2H_HOME to use another directory)
a2h init --dry-run    # preview what init would do; exits 10
a2h policy export > policy.yaml          # the default policy as an editable pack
a2h policy apply --file policy.yaml --dry-run
a2h contact add --id c_zhang --name 张总 --role boss --identity phone:+8613800000000
a2h contact find --role manager          # bosses count as managers
a2h brief get --to c_zhang --scenario bad_news   # how to write to 张总 about bad news
a2h draft check --to c_zhang --scenario bad_news --file draft.json   # exit 0 pass, 20 revise, 22 blocked
a2h schema            # every command, flag and exit code as JSON
a2h --help
```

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
