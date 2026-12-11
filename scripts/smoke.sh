#!/bin/sh
# Smoke test of a built a2h: init, the background workbench (started
# detached, reused, signed into, stopped), a decision trail, the digest
# and installing skills.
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

# Skills install from the binary and are recorded for updates; with the
# check off, version reports no update.
skills=$A2H_HOME/agent-skills
"$A2H" skills install --target "$skills" --format json | grep -q '"recorded": true' || fail "skills install"
[ -f "$skills/a2h-setup/SKILL.md" ] && [ -f "$skills/a2h-communicate/SKILL.md" ] || fail "skills not copied"
"$A2H" skills list --format json | grep -q '"up_to_date": true' || fail "skills list"
"$A2H" version --format json | grep -q '"update_available": false' || fail "version"

"$A2H" ui stop --format json | grep -q '"running": false' || fail "stop"
"$A2H" ui status --format json | grep -q '"running": false' || fail "still running after stop"
echo "smoke: ok"
