# 判断器评测集

一组小的标注数据，用 `a2h judge eval` 衡量判断器（见 [docs/judge.zh-CN.md](../../docs/judge.zh-CN.md)）。全部是合成数据：人来自示例通讯录，草稿是编的。[English](README.md)

`cases.json` 里有 15 份草稿：10 份中文，发给 `examples/people.yaml` 里的李工（`c_li`，同事）和刘总（`c_liu`，外部客户）；5 份英文，发给 `examples/en/people.yaml` 里的 Alex（`c_alex`）。其中 3 份是正常草稿（`fail: []`），其余每份违反一两条规矩：骂人、甩锅、编造事实、暗示人事变动、结论埋在后面且没有明确请求、「上次那个」、对客户乱承诺、对客户透露内部信息。

## 怎么跑

中文和英文的联系人在不同的通讯录里，所以两种语言各用一个 home：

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

不加 `--lang` 时，联系人不在当前通讯录里的用例会列出来并带 `skipped`。每次运行都会重新问判断器（加 `--cached` 才复用之前的回答），所以每份草稿都要花一次调用。

先看 `totals` 和 `rules[]`：`caught` 和 `missed` 统计标注的问题有没有抓到，`false_positives` 是草稿没违反却被判不通过的项，`unsure` 是判断器交给 subagent 的项。`drafts[]` 给出每份草稿的结论和这些清单；`not_asked` 是标注了、但对这个联系人不是判断项的规矩（由程序检查的，或者在这里不适用的）。

## 怎么扩充

每个用例是 `{"id", "lang", "to", "scenario", "text", "fail": [规矩 id]}`：

- `to` 是你要跑的那个通讯录里的联系人 id（多个用逗号隔开）；`scenario` 取自 `a2h scenario list`。
- `fail` 列出草稿违反的所有规矩的 id（`a2h rule list`）；正常草稿留空。按一个认真的读者会怎么判来标，而不是按你猜判断器会怎么判。
- 保持搭配：正常草稿能测出误报；只违反一条规矩的草稿，结果比违反很多条的好读。
- 只用编造的人、公司和数字（`example.com`、`+86138000000xx`），不要粘贴真实消息。
