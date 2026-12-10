# a2h examples

Everything here is synthetic: the people, numbers and ids are made up. [Chinese examples](README.zh-CN.md)

The English examples live in `en/` and go with the English default policy (`a2h init --lang en`). The Chinese ones (`people.yaml`, `drafts/`) go with the default Chinese policy.

| File | What |
| --- | --- |
| `en/people.yaml` | a small address book: Dana Chen (CEO; phone and email, accounts on Slack, WhatsApp and WeChat, personal limits, quiet hours and a personal rule), Sam Patel (manager), Alex Kim (peer; Slack and Telegram; turns off `one_core_ask` with `disable_rules`), Riley Park (direct report), Jordan Lee (external customer on WeChat and Teams); channels Slack, WeChat and Email |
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
a2h contact reach --to c_jordan --platform wechat # the WeChat account to message, unmasked, with quiet hours
a2h contact find --account slack.user_id=U0EXAMPLE2   # who is this Slack user? c_alex
a2h platform list                                 # known platforms and their fields

a2h scenario list                                 # ask_info, status_update, bad_news, ...
a2h brief get --to c_dana --scenario bad_news     # formality 4, no emoji, at most 3 lines, approval required
a2h brief get --to c_alex --scenario bad_news     # casual, emoji allowed, no approval
a2h brief get --to c_dana,c_alex --scenario status_update   # several recipients: strictest wins
a2h brief get --to c_dana --scenario bad_news --if-changed-since pv_0002   # {"unchanged": true, ...}

a2h draft check --to c_alex --scenario ask_info --file examples/en/drafts/pass.json          # exit 0
a2h draft check --to c_dana --scenario status_update --file examples/en/drafts/revise.json   # exit 20
a2h draft check --to c_dana --scenario bad_news --file examples/en/drafts/blocked.json       # exit 22
echo $?

# After sending the passing draft by your own means, record it (check_id from the pass above):
echo "final text as sent" > final.txt
a2h message log add --check-id ck_0001 --to c_alex --platform slack --account slack.user_id=U0EXAMPLE2 \
  --method computer_use --status sent --text-file final.txt   # flags: text_changed_after_check (not the checked text)
a2h message log list --flag text_changed
```

Things to try next:

- `a2h contact link --id c_alex --identity phone:+1-415-555-0199`, then link the same number to `c_sam`: exit 5 with the owner.
- `a2h contact add --id c_dana_teams --name "Dana Chen" --role boss --account teams:email=dana@example.com`, then `a2h contact merge --id c_dana_teams --into c_dana --dry-run`.
- `a2h contact account set --id c_sam --platform wechat --field wxid=wxid_example_sam --primary`, then `a2h contact reach --to c_sam`.
- `a2h policy export > mine.yaml`, edit a rule, `a2h policy apply --file mine.yaml --dry-run`.
