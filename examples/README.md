# a2h examples

Everything here is synthetic: the people, numbers and ids are made up. [Chinese examples](README.zh-CN.md)

The English examples live in `en/` and go with the English default policy (`a2h init --lang en`). The Chinese ones (`people.yaml`, `drafts/`) go with the default Chinese policy.

| File | What |
| --- | --- |
| `en/people.yaml` | a small address book: Dana Chen (CEO; phone, email and Slack identities, personal limits, quiet hours and a personal rule), Sam Patel (manager), Alex Kim (peer; turns off `one_core_ask` with `disable_rules`), Riley Park (direct report), Jordan Lee (external customer); channels Slack and Email |
| `en/drafts/pass.json` | to Alex, `ask_info`, exit 0 |
| `en/drafts/revise.json` | to Dana, `status_update`, exit 20 (too many lines) |
| `en/drafts/blocked.json` | to Dana, `bad_news`, exit 22 (promises "definitely") |

`internal/cli/examples_test.go` keeps these outcomes true.

## Walkthrough

```sh
export A2H_HOME=$(mktemp -d)      # a scratch home; leave unset to use ~/.a2h

a2h init --lang en                                         # default roles, scenarios and rules (pv_0001)
a2h policy apply --file examples/en/people.yaml --dry-run  # what would change; exit 10
a2h policy apply --file examples/en/people.yaml            # create the people (pv_0002)

a2h contact find --query Dana                     # c_dana, with reasons
a2h contact find --role manager                   # Sam, and Dana (boss extends manager)
a2h contact get --id c_dana                       # phone masked: +141****0100
a2h contact get --id c_dana --reveal              # unmasked

a2h scenario list                                 # ask_info, status_update, bad_news, ...
a2h brief get --to c_dana --scenario bad_news     # formality 4, no emoji, at most 3 lines, approval required
a2h brief get --to c_alex --scenario bad_news     # casual, emoji allowed, no approval
a2h brief get --to c_dana,c_alex --scenario status_update   # several recipients: strictest wins
a2h brief get --to c_dana --scenario bad_news --if-changed-since pv_0002   # {"unchanged": true, ...}

a2h draft check --to c_alex --scenario ask_info --file examples/en/drafts/pass.json          # exit 0
a2h draft check --to c_dana --scenario status_update --file examples/en/drafts/revise.json   # exit 20
a2h draft check --to c_dana --scenario bad_news --file examples/en/drafts/blocked.json       # exit 22
echo $?
```

Things to try next:

- `a2h contact link --id c_alex --identity phone:+1-415-555-0199`, then link the same number to `c_sam`: exit 5 with the owner.
- `a2h contact add --id c_dana_slack --name "Dana Chen" --role boss --identity slack_user_id:U0EXAMPLE9`, then `a2h contact merge --id c_dana_slack --into c_dana --dry-run`.
- `a2h policy export > mine.yaml`, edit a rule, `a2h policy apply --file mine.yaml --dry-run`.
