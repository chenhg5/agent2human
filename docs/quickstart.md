# a2h in 5 minutes

From zero to a checked draft, using synthetic people. [Chinese version](quickstart.zh-CN.md)

```sh
make build && export PATH=$PWD/bin:$PATH     # or: go install ./cmd/a2h
export A2H_HOME=$(mktemp -d)                 # try it in a scratch home (default ~/.a2h)

a2h init --lang en                           # English default roles, scenarios and rules
a2h policy apply --file examples/en/people.yaml   # synthetic people: Dana, Sam, Alex, Riley, Jordan

a2h contact find --query Dana                # -> c_dana (never guess ids)
a2h brief get --to c_dana --scenario bad_news
#   how to write to Dana about bad news: tone, at most 3 lines, no emoji,
#   must/should rules, template, the checks that will run, and that she must approve first

a2h draft check --to c_dana --scenario bad_news --file examples/en/drafts/blocked.json
echo $?                                      # 22: blocked, it promises "definitely"; see evidence and suggestions
a2h draft check --to c_alex --scenario ask_info --file examples/en/drafts/pass.json   # 0
```

The workbench, when you want it (the agent starts it in the background and gives you one link):

```sh
a2h ui ensure --page todo                    # {url, login_url, ...}: open login_url once; the browser stays signed in
a2h digest --format text                     # the week in a few lines, problems first
a2h ui stop
```

More in [examples/README.md](../examples/README.md). For agents, install the skill in [skills/a2h-communicate](../skills/a2h-communicate/SKILL.md): it teaches find, brief, draft, check, hand over.

Install the skills for your agent and keep a2h current (the skills are updated with it):

```sh
a2h skills install --target claude           # or codex, or a directory
a2h self-update --check                      # newer release? a2h also checks once a day in the background
a2h self-update                              # verified against the release checksums, replaced in place
```

Useful anytime: `a2h --help`, `a2h <noun> --help`, `a2h schema`.
