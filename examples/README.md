# a2h examples

Everything here is synthetic: the people, numbers and ids are made up.

| File | What |
|---|---|
| `people.yaml` | a small address book: 张总 (boss; phone, Lark and Slack identities, personal limits, quiet hours and a personal rule), 王经理 (manager), 李工 (peer; turns off `one_core_ask` with `disable_rules`), 小陈 (report), 刘总 (external customer); channels 飞书 and 邮件 |
| `drafts/pass.json` | to 李工, `ask_info` → exit 0 |
| `drafts/revise.json` | to 张总, `status_update` → exit 20 (too many lines) |
| `drafts/blocked.json` | to 张总, `bad_news` → exit 22 (promises 「一定」) |

`internal/cli/examples_test.go` keeps these outcomes true.

## Walkthrough

```sh
export A2H_HOME=$(mktemp -d)      # a scratch home; leave unset to use ~/.a2h

a2h init                                          # default roles, scenarios and rules (pv_0001)
a2h policy apply --file examples/people.yaml --dry-run   # what would change; exit 10
a2h policy apply --file examples/people.yaml      # create the people (pv_0002)

a2h contact find --query 张                       # → c_zhang, with reasons
a2h contact find --role manager                   # 王经理, and 张总 (boss extends manager)
a2h contact get --id c_zhang                      # phone masked: +86138****0000
a2h contact get --id c_zhang --reveal             # unmasked

a2h scenario list                                 # ask_info, status_update, bad_news, ...
a2h brief get --to c_zhang --scenario bad_news    # formality 4, no emoji, ≤3 lines, approval required
a2h brief get --to c_li --scenario bad_news       # casual, emoji allowed, no approval
a2h brief get --to c_zhang,c_li --scenario status_update   # several recipients: strictest wins
a2h brief get --to c_zhang --scenario bad_news --if-changed-since pv_0002   # {"unchanged": true, ...}

a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json          # exit 0
a2h draft check --to c_zhang --scenario status_update --file examples/drafts/revise.json # exit 20
a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json    # exit 22
echo $?
```

Things to try next:

- `a2h contact link --id c_li --identity phone:+86-139-0000-0000`, then link the same number to `c_wang` → exit 5 with the owner.
- `a2h contact add --id c_zhang_lark --name 张总 --role boss --identity lark_open_id:ou_example`, then `a2h contact merge --id c_zhang_lark --into c_zhang --dry-run`.
- `a2h policy export > mine.yaml`, edit a rule, `a2h policy apply --file mine.yaml --dry-run`.
