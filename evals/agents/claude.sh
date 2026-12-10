#!/bin/sh
# Agent adapter for Claude Code (`claude -p`), using the machine's existing login.
# The contract every adapter follows is in evals/README.md ("Adapters").
set -eu
cd "$EVAL_WORKDIR"
# A separate HOME keeps the operator's own CLAUDE.md, skills and settings out of the run.
export HOME="$EVAL_HOME"
model=${EVAL_MODEL:-sonnet}

if [ "$EVAL_ROLE" = judge ]; then
	claude -p --model "$model" --setting-sources project --tools "" \
		--output-format stream-json --verbose <"$EVAL_PROMPT_FILE" >"$EVAL_LOG"
	exec "$EVAL_SELF" claude-log --log "$EVAL_LOG"
fi

# Group B: install the skill where Claude Code finds project skills.
if [ -n "${EVAL_SKILL_DIR:-}" ]; then
	mkdir -p .claude/skills
	cp -R "$EVAL_SKILL_DIR" .claude/skills/
fi
claude -p --model "$model" --setting-sources project \
	--allowedTools "Bash Read Write Edit Glob Grep Skill" \
	--disallowedTools "WebFetch WebSearch Agent Task" \
	--output-format stream-json --verbose <"$EVAL_PROMPT_FILE" >"$EVAL_LOG"
