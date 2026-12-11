#!/bin/sh
# Smoke test of a built a2h: init, the background workbench (started
# detached, reused, signed into, stopped), a decision trail, the digest,
# a voice correction from an edited approval, and installing skills.
# Usage: scripts/smoke.sh [path/to/a2h]   (make smoke builds it first)
set -eu
A2H=${1:-bin/a2h}
case $A2H in /*) ;; *) A2H=$(pwd)/$A2H ;; esac
A2H_HOME=$(mktemp -d)
export A2H_HOME
export A2H_NO_UPDATE_CHECK=1 # never reach GitHub from a test
trap '"$A2H" ui stop >/dev/null 2>&1 || true; rm -rf "$A2H_HOME"' EXIT
fail() { echo "smoke: $*" >&2; [ -f "$A2H_HOME/ui.log" ] && cat "$A2H_HOME/ui.log" >&2; exit 1; }

"$A2H" version --format json | grep -q '"schema_version"' || fail "version"
"$A2H" init >/dev/null || fail "init"
"$A2H" contact add --id c_li --name 李工 --role peer >/dev/null || fail "contact add"

# The workbench starts in the background and outlives this shell's command.
first=$("$A2H" ui ensure --page setup --format json) || fail "ui ensure"
echo "$first" | grep -q '"started": true' || fail "first ensure did not start it: $first"
login=$("$A2H" ui ensure --page todo --format text) || fail "second ensure"
echo "$login" | grep -q '^http://127\.0\.0\.1:[0-9]*/?' || fail "login url: $login"
echo "$login" | grep -q 'token=' && echo "$login" | grep -q 'page=todo' || fail "login url: $login"
second=$("$A2H" ui ensure --format json)
echo "$second" | grep -q '"started": false' || fail "a second ensure started another: $second"
port1=$(echo "$first" | sed -n 's/.*"port": \([0-9]*\).*/\1/p')
port2=$(echo "$second" | sed -n 's/.*"port": \([0-9]*\).*/\1/p')
[ "$port1" = "$port2" ] || fail "port changed: $port1 $port2"
"$A2H" ui status --format json | grep -q '"running": true' || fail "status"
[ "$(stat -c %a "$A2H_HOME/ui.json" 2>/dev/null || stat -f %Lp "$A2H_HOME/ui.json")" = 600 ] || fail "ui.json is not 0600"

# The sign-in link works once, in a browser-like client, when curl is here.
if command -v curl >/dev/null 2>&1; then
	base=http://127.0.0.1:$port1
	token=$(echo "$login" | sed -n 's/.*token=\([^&]*\).*/\1/p')
	jar=$A2H_HOME/jar
	code=$(curl -s -o /dev/null -w '%{http_code}' -c "$jar" -H "Origin: $base" --data "token=$token&page=todo" "$base/session")
	[ "$code" = 303 ] || fail "sign in: HTTP $code"
	code=$(curl -s -o /dev/null -w '%{http_code}' -b "$jar" "$base/api/contacts")
	[ "$code" = 200 ] || fail "signed-in API: HTTP $code"
	code=$(curl -s -o /dev/null -w '%{http_code}' -H "Origin: $base" --data "token=$token" "$base/session")
	[ "$code" = 401 ] || fail "the link worked twice: HTTP $code"
fi

# A decision made in the conversation is on record; the digest shows it.
"$A2H" rule off --id no_insults --for c_li --yes --via chat --said "ok" >/dev/null || fail "rule off"
"$A2H" policy history --limit 1 --format json | grep -q '"via": "chat"' || fail "policy history"
"$A2H" digest --no-link --format text | grep -q . || fail "digest"

# Writing in the user's voice: the user edits a ghostwritten draft before
# approving it; the edit is kept as a voice correction and the next brief
# for that person shows it. The judge is a tiny script that says yes.
judge=$A2H_HOME/judge.sh
cat > "$judge" <<'JUDGE'
#!/bin/sh
ids=$(tr -d '\n' | grep -o '"id": *"[^"]*"' | sed 's/.*"\([^"]*\)"$/\1/')
printf '{"answers":['; sep=
for i in $ids; do printf '%s{"rule_id":"%s","ok":true,"quote":"","reason":"fine"}' "$sep" "$i"; sep=,; done
printf ']}\n'
JUDGE
"$A2H" judge set --type command --command "sh $judge" >/dev/null || fail "judge set"
"$A2H" contact update --id c_li --identity-mode as_user --yes >/dev/null || fail "as_user"
printf '{"text": "李工，您好，项目要延期两天，测试环境出了故障，辛苦了。"}' > "$A2H_HOME/d.json"
check=$("$A2H" draft check --to c_li --file "$A2H_HOME/d.json" --format json) || true
ck=$(echo "$check" | sed -n 's/^  "check_id": "\(ck_[0-9]*\)".*/\1/p')
[ -n "$ck" ] || fail "draft check: $check"
ap=$("$A2H" approval request --check-id "$ck" --format json | sed -n 's/^  "id": "\(ap_[0-9]*\)".*/\1/p')
[ -n "$ap" ] || fail "approval request"
printf '李工，项目延期两天，测试环境出故障了。' > "$A2H_HOME/e.txt"
"$A2H" approval approve --id "$ap" --text-file "$A2H_HOME/e.txt" --via chat --said "这样写" >/dev/null || fail "approve with an edit"
"$A2H" voice list --contact c_li --format json | grep -q '"source": "approval_edit"' || fail "voice list"
"$A2H" brief get --to c_li --format json | grep -q '测试环境出故障了' || fail "brief corrections"

# A message format: weekly_report picked for one person; the brief names
# it, a draft written in its slots passes, and renders as a Lark card.
"$A2H" contact add --id c_ops --name 运维小组 --role peer >/dev/null || fail "contact add c_ops"
"$A2H" knob set --scope contact:c_ops --set format.template=weekly_report >/dev/null || fail "knob set format.template"
"$A2H" brief get --to c_ops --format json | grep -q '"id": "weekly_report"' || fail "brief format"
printf '{"slots": {"title": "支付组周报", "progress": ["回调重试上线"]}}' > "$A2H_HOME/w.json"
check=$("$A2H" draft check --to c_ops --file "$A2H_HOME/w.json" --format json) || fail "format draft: $check"
ck=$(echo "$check" | sed -n 's/^  "check_id": "\(ck_[0-9]*\)".*/\1/p')
"$A2H" draft render --check-id "$ck" --channel lark --format json | grep -q '"schema": "2.0"' || fail "lark card"

# Skills install from the binary and are recorded for updates; with the
# check off, version reports no update.
skills=$A2H_HOME/agent-skills
"$A2H" skills install --target "$skills" --format json | grep -q '"recorded": true' || fail "skills install"
[ -f "$skills/a2h-setup/SKILL.md" ] && [ -f "$skills/a2h-communicate/SKILL.md" ] || fail "skills not copied"
"$A2H" skills list --format json | grep -q '"up_to_date": true' || fail "skills list"
"$A2H" version --format json | grep -q '"update_available": false' || fail "version"

# A backup restores into an empty home with the same people and log, and
# leaves the page's state and the update cache behind.
"$A2H" backup create --output "$A2H_HOME/b.tar.gz" --format json | grep -q '"schema_version"' || fail "backup create"
tar -tzf "$A2H_HOME/b.tar.gz" | grep -qE 'ui|update' && fail "backup holds machine files"
moved=$(mktemp -d)
A2H_HOME=$moved "$A2H" backup restore --file "$A2H_HOME/b.tar.gz" --yes --format json >/dev/null || fail "backup restore"
[ "$(A2H_HOME=$moved "$A2H" message log list --format json)" = "$("$A2H" message log list --format json)" ] || fail "restored log differs"
rm -rf "$moved"

"$A2H" ui stop --format json | grep -q '"running": false' || fail "stop"
"$A2H" ui status --format json | grep -q '"running": false' || fail "still running after stop"
echo "smoke: ok"
