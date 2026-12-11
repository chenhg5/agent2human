# Local web interface

`a2h ui` opens a local workbench for checking drafts and inspecting communication policy. Use the same initialized database as the CLI.

```sh
a2h init --lang en
a2h policy apply --file examples/en/people.yaml
a2h ui
```

The example directory contains fictional contacts. If you already use a2h, start with `a2h ui` to keep your existing policy. Set `A2H_HOME` to test with a separate database.

## Start and stop

- `a2h ui` opens a browser on a free IPv4 loopback port.
- `a2h ui --no-open` prints the entry URL without opening a browser. With non-terminal stdout or `--format json`, the startup response is an object with `url` and `pid`.
- `a2h ui --port 8080` requests port 8080. The default `0` selects a free port.
- Press Ctrl+C to stop the server. `a2h ui --help` and `a2h schema ui` describe the command.

Treat the URL printed at startup as a temporary credential. The first visit exchanges its token for an HttpOnly session cookie and redirects to a clean URL. Reload the clean URL in that browser. Restart a2h to get a new entry URL. The server binds only to `127.0.0.1`, checks the request Host, and requires its own Origin on draft checks.

## Use the workbench

- **Draft check.** Pick one or more people, a scenario, and optionally a channel. Enter a structured draft or plain text. Changes run after a short pause. Use Command+Enter or Ctrl+Enter to check now. The preview numbers non-blank lines and highlights evidence. Focus or hover a failed check to emphasize its evidence. Copy result copies the checked text. A passing verdict can still require a person's approval.
- **Brief preview.** Select a layer to filter the resolved rules, style settings, and checks. Hover a source label for its machine ID. When recipients differ, the merged style settings identify whose value was used.
- **Contacts.** Search the address book and browse by role. Arrow keys or J and K move through the list. Identity values are masked by default. Show identities reveals values in the current detail view, and Hide identities or leaving that contact removes them from the view.
- **Information boundaries.** Contacts and groups show their clearance and its source, briefs show withheld categories, and Sensitive information lists the categories and keywords defined in the policy.
- **Group briefs and finding people.** Browse contact facts and group membership, open a chat’s brief to see who needs a mention, or choose Find who to ask from the command palette.
- **Platform accounts and records.** Contacts groups accounts by platform and reveals identifiers on demand. Records filters the message log, by sender identity too (sent by an agent or ghostwritten), and shows stored text and the linked draft check.
- **Setup review.** `a2h setup review` (or `a2h ui --page setup`) opens Setup review. The bar at the top shows how many imported people are confirmed, guessed, still to ask or skipped, and the apps they came from; Confirm all accepts the guesses and tells the waiting agent you are done. Pick someone on the left to see a2h's evidence, change their role, familiarity or clearance (saved at once and marked as yours), skip them, or merge a likely duplicate. Groups show their members; mark the key ones. How you write lists the statistics setup recorded, overall and to this person, and the example sentences you picked; add or remove examples there. Without a setup session the page explains how to start one.
- **Guesses, avatars and ghostwriting.** A dashed Guessed tag marks values setup guessed; hover it for the evidence. Confirm on a contact makes the guesses yours. Contacts show their avatar when a2h has one, and a Ghostwritten tag when messages to them are written in your voice, with a warning for external people. A ghostwriting brief adds Your voice: the habits, address, openings, closings, catchphrases and examples the agent should follow, each with its source. Voice hints in draft checks use a lighter style than suggestions, and approvals that ghostwriting requires are labelled Ghostwritten.
- **Search and appearance.** Command+K or Ctrl+K opens search, and Escape closes it. The appearance switch at the top right chooses System, Light, or Dark; it defaults to System. The language menu at the bottom of the sidebar, next to the a2h version, switches between the browser default, Simplified Chinese, and English; the command palette's Change interface language opens it too. The browser remembers your choice, and policy text and draft check explanations keep their configured language.

- **Edit a contact.** Edit on a contact changes the name, title, organization, locale and notes; the primary role, familiarity, reporting line and clearance; and aliases and responsibilities. Save checks the values like `a2h contact update` and writes one new policy version; Command+Enter or Ctrl+Enter saves and Escape cancels. A changed guess becomes the user's. Photos are saved as soon as they are chosen and stay on this computer. Ghostwriting, platform accounts and identities, and adding or deleting contacts are still done with the CLI.

The UI checks drafts locally and displays approval guidance. It has no send action or model scoring, and edits only contacts.

## Build and verify

The compiled assets are checked in and embedded by Go. A normal Go build or release uses those assets directly. For frontend changes, use Node.js 22.12 or newer and run:

```sh
make web
cd web
npx playwright install chromium
cd ..
make web-test
```

The frontend build checks the gzip budget: at most 200,000 bytes of JavaScript for the first screen (draft check, brief, contacts), and 300,000 for all pages; groups, records, sensitive information and setup review load on demand. Browser tests start the real Go CLI with a temporary policy database.
