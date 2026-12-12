# Relationship component evaluation

`cases.json` has 14 fictional conversation pairs: Chinese workplace, English customer, Japanese honorific, and family/friends. Every pair labels memory kinds and structural properties, whether the outgoing message expects a reply, and the reply's result and tone. Two cases also label an existing obligation closed by a reply or a relative due date anchored to a fixed message time. A Japanese pair uses the English a2h prompt because a2h currently offers English and Chinese prompts; the message itself remains Japanese.

The free CI flow test in `internal/cli/relationship_test.go` uses fixed model output and checks propose, automatic confirmation, incoming retention, outcome update, brief, digest and derived `no_reply`. It measures wiring, not model accuracy.

For a real model, build a2h and run this manually with a Claude CLI already logged in:

```sh
make build
python3 evals/relationship/run-manual.py --model sonnet --only zh-office-1,en-customer-1
python3 evals/relationship/run-manual.py --model sonnet --out evals/runs/relationship-full.json
```

The script asks the model to answer the actual `memory_prompt` and `outcome_prompt` returned by a2h, with tools disabled as in the existing judge eval. It compares structural memory labels, `expects_reply`, `result`, and `tone`, and prints precision/recall and per-group accuracy. Predictions go under ignored `evals/runs/` for human review. Semantic equivalence of differently worded memory text still needs a human review; a score alone cannot settle that. No model call runs in CI.
