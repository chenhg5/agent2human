#!/usr/bin/env python3
"""Manual, paid model check of the relationship prompts; never run in CI."""
import argparse
import collections
import json
import os
import pathlib
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
CASES = json.loads((pathlib.Path(__file__).with_name('cases.json')).read_text())


def command(args, home):
    env = dict(os.environ, A2H_HOME=str(home), A2H_NO_UPDATE_CHECK='1')
    proc = subprocess.run(args, env=env, text=True, capture_output=True, check=False)
    if proc.returncode:
        raise RuntimeError(f'{args[:4]}: {proc.returncode}: {proc.stderr}')
    return json.loads(proc.stdout)


def model(prompt, model_name):
    proc = subprocess.run(['claude', '-p', '--model', model_name, '--tools', '',
                           '--output-format', 'text'], input=prompt, text=True,
                          capture_output=True, check=True)
    answer = proc.stdout.strip()
    if answer.startswith('```'):
        answer = answer.split('\n', 1)[1].rsplit('```', 1)[0].strip()
    return json.loads(answer)


def labels(items):
    default_owes = {'promise': 'me', 'awaiting': 'them'}
    return collections.Counter((item['kind'], item.get('owes') or default_owes.get(item['kind'], ''),
                                bool(item.get('due_at') or item.get('due')))
                           for item in items)


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--bin', default=str(ROOT / 'bin/a2h'))
    p.add_argument('--model', default='sonnet')
    p.add_argument('--only', default='', help='comma-separated case ids')
    p.add_argument('--out', default=str(ROOT / 'evals/runs/relationship-manual.json'))
    a = p.parse_args()
    selected = set(a.only.split(',')) if a.only else None
    rows = []
    for case in CASES:
        if selected and case['id'] not in selected:
            continue
        with tempfile.TemporaryDirectory() as tmp:
            home = pathlib.Path(tmp)
            cli = lambda *args: command([a.bin, *args], home)
            cli('init', '--lang', case['lang'])
            cli('contact', 'add', '--id', 'c_eval', '--name', 'Example Person', '--role', 'peer')
            if 'timezone' in case:
                cli('knob', 'set', '--scope', 'global', '--set', 'timing.timezone=' + case['timezone'])
            seed = case.get('open_memory')
            open_id = None
            if seed:
                saved = cli('memory', 'add', '--contact', 'c_eval',
                            '--kind', seed['kind'], '--text', seed['text'])
                open_id = saved['id']
            timestamp = ('--sent-at', case['sent_at']) if 'sent_at' in case else ()
            sent = cli('message', 'log', 'add', '--to', 'c_eval', '--method', 'cli',
                       '--status', 'sent', '--text', case['out'], *timestamp)
            memory = model(sent['memory_prompt'] + '\nReturn only the JSON object.', a.model)
            with (home / 'out-items.json').open('w') as file:
                json.dump(memory, file)
            cli('memory', 'propose', '--contact', 'c_eval', '--file', str(home / 'out-items.json'))
            incoming = cli('message', 'log', 'add', '--direction', 'in', '--from', 'c_eval',
                           '--reply-to', sent['message']['id'], '--text', case['in'])
            incoming_memory = model(incoming['memory_prompt'] + '\nReturn only the JSON object.', a.model)
            outcome = model(incoming['outcome_prompt'] + '\nReturn only the JSON object.', a.model)
            with (home / 'in-items.json').open('w') as file:
                json.dump(incoming_memory, file)
            cli('memory', 'propose', '--contact', 'c_eval', '--file', str(home / 'in-items.json'))
            expectation_flag = '--expects-reply' if memory.get('expects_reply') else '--no-expects-reply'
            cli('message', 'outcome', 'set', '--id', sent['message']['id'], expectation_flag)
            cli('message', 'outcome', 'set', '--id', sent['message']['id'],
                '--result', outcome['result'], '--tone', outcome.get('tone', ''),
                '--tags', ','.join(outcome.get('tags', [])))
            expected = case['expect']
            want = labels(expected['memories'])
            got = labels(memory.get('items', []) + incoming_memory.get('items', []))
            matched = sum((want & got).values())
            row = {'id': case['id'], 'group': case['group'], 'memory_tp': matched,
                   'memory_predicted': sum(got.values()), 'memory_expected': sum(want.values()),
                   'expects_reply_ok': memory.get('expects_reply') == expected['expects_reply'],
                   'result_ok': outcome.get('result') == expected['result'],
                   'tone_ok': outcome.get('tone') == expected['tone'],
                   'memory_output': memory, 'incoming_memory_output': incoming_memory,
                   'outcome_output': outcome}
            if 'needs_reply' in expected:
                row['needs_reply_ok'] = incoming_memory.get('needs_reply') == expected['needs_reply']
            if 'resolve_open_memory' in expected:
                row['resolution_ok'] = (open_id in incoming_memory.get('resolves', [])) == expected['resolve_open_memory']
            if 'due_date' in expected:
                row['due_date_ok'] = any(item['kind'] == 'promise' and
                                         (item.get('due_at') or '')[:10] == expected['due_date']
                                         for item in memory.get('items', []))
            rows.append(row)
            print(case['id'], 'memory', f'{matched}/{sum(want.values())}',
                  'expects', row['expects_reply_ok'], 'result', row['result_ok'],
                  'tone', row['tone_ok'],
                  *(f'{key}={row[key]}' for key in ('needs_reply_ok', 'resolution_ok', 'due_date_ok') if key in row),
                  flush=True)
    out = pathlib.Path(a.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(rows, ensure_ascii=False, indent=2) + '\n')
    for group in sorted({row['group'] for row in rows}):
        group_rows = [row for row in rows if row['group'] == group]
        tp = sum(row['memory_tp'] for row in group_rows)
        pred = sum(row['memory_predicted'] for row in group_rows)
        want = sum(row['memory_expected'] for row in group_rows)
        print(group, 'memory precision', round(tp / pred, 3) if pred else 1,
              'recall', round(tp / want, 3) if want else 1,
              'expects/result/tone correct', *(sum(row[k] for row in group_rows)
              for k in ('expects_reply_ok', 'result_ok', 'tone_ok')))
    print('predictions:', out)


if __name__ == '__main__':
    main()
