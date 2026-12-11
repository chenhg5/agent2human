# a2h examples

Everything here is synthetic: the people, numbers and ids are made up. [Chinese examples](README.zh-CN.md)

The English examples live in `en/` and go with the English default policy (`a2h init --lang en`). The Chinese ones (`people.yaml`, `drafts/`) go with the default Chinese policy.

| File | What |
| --- | --- |
| `en/people.yaml` | a small address book: Dana Chen (CEO; phone and email, accounts on Slack, WhatsApp and WeChat, personal limits, quiet hours and a personal rule), Sam Patel (manager), Alex Kim (peer; Slack and Telegram; turns off `one_core_ask` with `disable_rules`), Riley Park (direct report), Morgan Diaz (ops), Jordan Lee (external customer on WeChat and Teams; tier A); everyone has a familiarity, a manager and responsibilities; the payments project `g_pay` (who does what in it) and its Slack channel `g_pay_chat`; a custom attribute `customer_tier`; channels Slack, WeChat and Email |
| `en/drafts/pass.json` | to Alex, `ask_info`: exit 21 (rules pass; tone to judge), then 0 after `draft judge` |
| `en/drafts/revise.json` | to Dana, `status_update`, exit 20 (too many lines) |
| `en/drafts/blocked.json` | to Dana, `bad_news`, exit 22 (promises "definitely") |
| `judge-eval/cases.json` | 15 labelled drafts (10 Chinese, 5 English) for `a2h judge eval`; see `judge-eval/README.md` |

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
a2h brief get --to c_dana --scenario bad_news --if-none-match be_...   # {"unchanged": true, ...}
a2h brief get --to c_dana --plain                 # five to eight plain sentences, each with its source

a2h draft check --to c_alex --scenario ask_info --file examples/en/drafts/pass.json          # exit 21: a subagent judges judge_prompt
a2h draft judge --check-id ck_0001 --file answers.json                                        # exit 0
a2h draft check --to c_dana --scenario status_update --file examples/en/drafts/revise.json   # exit 20
a2h draft check --to c_dana --scenario bad_news --file examples/en/drafts/blocked.json       # exit 22
echo $?

# After sending the passing draft by your own means, record it (check_id from the pass above):
echo "final text as sent" > final.txt
a2h message log add --check-id ck_0001 --to c_alex --platform slack --account slack.user_id=U0EXAMPLE2 \
  --method computer_use --status sent --text-file final.txt   # flags: text_changed_after_check (not the checked text)
a2h message log list --flag text_changed
```

Finding people, writing to a chat, familiarity:

```sh
a2h contact find --about "Tell ops on the payments project we release tonight"   # Morgan: their role in the project is ops
a2h group get --id g_pay                                   # members, their roles in it, key members, linked chat
a2h contact reach --to g_pay_chat --platform slack         # the channel_id, and the key member's (Dana's) Slack account to @ her
a2h brief get --to g_pay_chat --scenario status_update --channel slack
                                                           # chat rules; Dana is a key member, so her 3-line limit binds the chat message
a2h brief get --to g_pay --scenario status_update          # exit 3: a project cannot receive messages; the suggestion names its chat
a2h contact update --id c_dana --familiarity close --dry-run   # only familiarity: tone changes, the line limit does not
a2h contact familiarity suggest --id c_alex                # a suggestion from the message log; writes nothing
a2h disclosure check --to c_casey --topic "How are bonuses paid this year?"   # an intern is public: not allowed; the suggestion says how to decline
a2h brief get --to c_casey --scenario ask_info            # disclosure.withheld lists the categories to stay away from
a2h attribute list                                         # customer_tier: description, values, who uses it
a2h contact update --id c_alex --attr customerTier=B       # exit 2 unknown_attribute, suggests customer_tier
```

Things to try next:

- `a2h contact link --id c_alex --identity phone:+1-415-555-0199`, then link the same number to `c_sam`: exit 5 with the owner.
- `a2h contact add --id c_dana_teams --name "Dana Chen" --role boss --account teams:email=dana@example.com`, then `a2h contact merge --id c_dana_teams --into c_dana --dry-run`.
- `a2h contact account set --id c_sam --platform wechat --field wxid=wxid_example_sam --primary`, then `a2h contact reach --to c_sam`.
- `a2h policy export > mine.yaml`, edit a rule, `a2h policy apply --file mine.yaml --dry-run`.
