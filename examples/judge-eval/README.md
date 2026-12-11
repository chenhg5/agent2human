# Judge eval set

A small labelled set for measuring a judge with `a2h judge eval` (see [docs/judge.md](../../docs/judge.md)). Everything is synthetic: the people come from the example address books, and the drafts are made up. [Chinese](README.zh-CN.md)

`cases.json` holds 15 drafts: 10 in Chinese to Li (`c_li`, a peer) and Liu (`c_liu`, an external customer) from `examples/people.yaml`, and 5 in English to Alex (`c_alex`) from `examples/en/people.yaml`. Three are good drafts (`fail: []`); each of the others breaks one or two rules (insults, blame, made-up facts, hinting at personnel changes, a buried conclusion and no clear ask, "that thing from last time", promises to a customer, internal details to a customer).

## Running it

The Chinese and English contacts live in different address books, so run each language in its own home:

```sh
export A2H_HOME=$(mktemp -d)
a2h init
a2h policy apply --file examples/people.yaml
a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY
a2h judge eval --file examples/judge-eval/cases.json --lang zh

export A2H_HOME=$(mktemp -d)
a2h init --lang en
a2h policy apply --file examples/en/people.yaml
a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY
a2h judge eval --file examples/judge-eval/cases.json --lang en
```

Without `--lang`, cases whose contact is not in the current address book are listed with `skipped`. Every run asks the judge again (add `--cached` to reuse answers), so each run costs a call per draft.

Read `totals` and `rules[]` first: `caught` and `missed` count the labelled problems, `false_positives` the items failed on drafts that do not break them, `unsure` the items the judge left to a subagent. `drafts[]` shows each draft's verdict and lists; `not_asked` names labels that are not items of tone and judgment for that contact (programmatic checks, or rules that do not apply there).

## Adding cases

Each case is `{"id", "lang", "to", "text", "fail": [rule ids]}`:

- `to` is a contact id in the address book you run against (several are separated by commas). Sets written before v0.11 may still carry `scenario`: it is ignored, with a warning.
- `fail` lists every rule the draft breaks, by id (`a2h rule list`); leave it empty for a good draft. Label what a careful reader would say, not what you expect the judge to say.
- Keep a mix: good drafts catch false alarms, and a draft that breaks one rule is easier to read in the results than one that breaks many.
- Use made-up people, companies and numbers only (`example.com`, `+86138000000xx`); never paste real messages.
