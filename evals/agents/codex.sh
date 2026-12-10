#!/bin/sh
# Agent adapter for the Codex CLI (`codex exec`), using the machine's existing login.
# Untested sketch: check the flags against your codex version before a real run.
# The contract every adapter follows is in evals/README.md ("Adapters").
set -eu
cd "$EVAL_WORKDIR"
model=${EVAL_MODEL:-}
margs=""
[ -n "$model" ] && margs="--model $model"

if [ "$EVAL_ROLE" = judge ]; then
	# shellcheck disable=SC2086
	codex exec $margs --sandbox read-only --skip-git-repo-check \
		--output-last-message "$EVAL_LOG.last" - <"$EVAL_PROMPT_FILE" >"$EVAL_LOG" 2>&1
	exec cat "$EVAL_LOG.last"
fi

# Group B: Codex reads AGENTS.md, so the skill goes there.
if [ -n "${EVAL_SKILL_DIR:-}" ]; then
	cp "$EVAL_SKILL_DIR/SKILL.md" AGENTS.md
fi
# shellcheck disable=SC2086
codex exec $margs --sandbox workspace-write --skip-git-repo-check \
	--json - <"$EVAL_PROMPT_FILE" >"$EVAL_LOG" 2>&1
