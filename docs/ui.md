# Local web interface

In remote mode, run `a2h ui` on a paired machine after upgrading both it and the hub. The local browser can list, add, edit, delete and restore rules on that hub through the pairing. The page shows the destination URL and retains its local sign-in. If the hub is unavailable or the pairing is revoked, requests fail. The remote rules page is available in the foreground; use the workbench on the hub for the other pages.

`a2h ui` opens a local workbench for the people your agents write to: who they are, what to keep in mind with each, the rules behind that, and what was sent. It uses the same database as the CLI.

```sh
a2h init --lang en
a2h policy apply --file examples/en/people.yaml
a2h ui
```

The example directory contains fictional contacts. If you already use a2h, run `a2h ui` alone to keep your policy. Set `A2H_HOME` to try it with a separate database.

![Dana Chen's facts and communication rules in the workbench](images/ui-person-en.png)

## Start and stop

You do not need to keep the workbench open: most things get done in the conversation with your agent. The workbench is there when you want it, at the start (to confirm the people setup found) and when you look back.

**On demand (agents).** `a2h ui ensure --open [--page todo|setup|messages|people/<id>|approval/<ap>]` makes sure the workbench runs and opens its sign-in page in the local browser. On success it returns only `{opened: true, page, url}`: `url` has no token. Without `--open`, it returns `{url, login_url, pid, port, started}` for a user on another machine. If local opening fails (for example, a headless or SSH session), it returns `opened: false`, `open_error` and `login_url` so the agent can give the link to the user. For a paired client, use foreground `a2h ui` to open the remote rules workbench.

- **Background.** If the workbench is not running, `ensure` starts it in the background, detached from the terminal that asked: closing the agent's terminal does not stop it. If it is running, `ensure` reuses it (`started: false`).
- **One port.** The port is chosen once and kept in `A2H_HOME/ui.json` (mode 0600, with the control secret), so links keep the same address. If another program has taken it, a new port is chosen and recorded.
- **Sign-in link.** Treat `login_url` as a temporary credential and give it only to the user when they cannot open the page locally. It works once and for 15 minutes. The browser then stays signed in for 30 days (sessions are kept in `A2H_HOME/ui_sessions.json`, as hashes only): opening `url` again, even after the workbench restarted, needs no link. A browser that is already signed in can open a new link too; the link is then simply not used. When the session has expired, or in another browser, the page says to ask your agent for a new sign-in link.
- **Deep links.** `url` points at the page: `#todo`, `#setup`, `#messages`, `#people/c_li`, and `#todo/ap_0003` for one draft waiting for you. The draft a link points at is opened and outlined (a decided one opens the Decided list); an id that is not there is said in plain words instead of opening something else. When the browser session ends while a page is open, the page says the sign-in has expired and that one sentence to the agent gets a new link; nothing is lost.
- **Stopping.** The background workbench stops by itself after 60 minutes without a request. While drafts wait for your look or setup left people to confirm, it stays up to 24 hours. `a2h ui status` says whether it runs, its port and pid and when it was last used; `a2h ui stop` stops it.

On WSL, `--open` uses Windows browser integration through `rundll32.exe`; if interop is unavailable, it falls back to `login_url`.

**In a terminal.** `a2h ui` runs the workbench in the foreground, as before:

- `a2h ui` opens a browser on a free IPv4 loopback port.
- `a2h ui --no-open` prints the entry URL without opening a browser. With non-terminal stdout or `--format json`, the startup response is an object with `url` and `pid`.
- `a2h ui --port 8080` requests port 8080. The default `0` selects a free port.
- Press Ctrl+C to stop the server. `a2h ui --help` and `a2h schema ui` describe the command.

Treat any sign-in link as a temporary credential. Select **Open workbench** to exchange the token for an HttpOnly session cookie and go to the workbench. Link previews can load the entry page without using the token. Either way, the workbench binds only to `127.0.0.1`, checks the request Host, and requires its own Origin on every write.

## Pages

The sidebar has five pages, and Settings at the bottom; the workbench opens on Home. Every page has its own address (`#people/c_dana`, `#rules/role:manager`, `#messages/ml_0003`), so the browser's back button and bookmarks work.

- **Home.** How things stand. A greeting and one line: how many things need you (with Open To do) or that all is clear, and how many messages went out in the last 7 days. Messages sent shows that count against the week before and a bar for each of the last 14 days (hover or focus a bar for its count and problems; today's bar is the strong one). How they went out gives the share checked before sending and sent as checked, then the count for each kind of problem. Three cards lead to People (people, group chats, public places), Rules (rules and rule packs in use) and the tone checker in Settings. Latest messages lists the last five, and Getting set up lists what is left to set up until everything is done.
- **To do.** What needs you now. At the top, This week: problems first (sent with a problem, waiting for you, people to confirm, changes you agreed to, messages signed differently because you asked for that one), then how much was sent and how many drafts you decided and where; one line when all is well. First, messages an agent asked you to look at before sending (below). Then the sent messages with a problem (sent without your check, sent without a check, or changed after the check), each showing its text, recipient and problem; open one to see it in Messages. Then people from setup still to confirm. The number next to To do counts them all. With nothing left, the page says it is all caught up, lists what it watches (each at zero), and offers the messages and Home. Each decided draft shows where you decided (on the web, in a conversation, from the command line) and, from a conversation, your own words.
- **People.** Everyone you write to, your group chats and the places you post publicly; switch between People, Group chats and Public at the top of the list. New public place, under the Public list, asks for the platform (type any name; a few common ones fill it in), a name and who reads it; a public place's page shows its fixed guardrails, the rules that apply when posting there, and a box to try a draft. Search, or filter by role, tag, platform, or people still to confirm. Hover over someone's picture to tick them; tick several to add or remove a tag, or add a role, for all of them at once. New contact, under the list, adds a contact with its accounts.
- **Rules.** Every rule by where it comes from: Anywhere (the baseline for everything you write), direct messages, group chats or public posts, a platform, a role or tag, and one person or chat. The rules that come by default (no insults, never deny being an agent, nothing beyond what someone may know) sit under Anywhere and can be changed like any other. Add, edit or delete a rule there, and manage tags. Deleting a rule that must hold (must, don't bring up, you check it first) first says what changes and for how many people. When default rules have been deleted, Anywhere shows Restore default rules with their number: put each back exactly as it came, automatic checks included. A rule pack's page shows where it is attached (switches for direct messages, group chats and public posts, plus any tags), its rules, and lets you edit, turn off or delete it; New rule pack makes one. A platform is just a name you type, any name: add a layer for it (say Mastodon, or a name in your own language) and put its rules there, such as "at most 500 characters" with an automatic check; there are no platform settings. The Rules list has a search box; each place a rule can hang shows an icon for its kind and its number of rules on the right. On the Rules page, the Platform group lists the platforms in use (on public places, accounts and existing rules); Rules for a platform… opens a layer for any name. When rules or settings are still on a scenario (scenarios were removed in v0.11), a note at the top lists them: they no longer apply; click a rule to move it to a person, chat, tag or anywhere else. Under More, the Change log lists every change to rules and people: when, what in words, where you agreed, the warning you agreed to, and your own words. When adding a rule, Check automatically offers plain templates: body at most N characters, title at most N characters, or none of these words; choosing one writes the sentence for you.
- **Messages.** What agents logged as sent, newest first, grouped by day; each row leads with what was said, then who it went to, the platform and any problem. Search covers the text and the recipients, with matches marked; filter by problem (sent without your check, without a check, changed after the check), by signature (as the agent or as you) and by platform. The line under the search counts what is shown; Clear filters resets everything. Click a row to open it in place: each problem explained in a sentence, the full text when the row cut it short, and how it went out (recipient, time, check result, who judged its tone, signature, any approval, how it was sent and the rules version). A message sent as you to one person has **How I'd say it**: the text to rewrite, what was off (too formal, too long, too short, doesn't sound like me, wrong way to address them, word choice, got the facts wrong, something else) and an optional why. Got the facts wrong is about content, so it is not used to learn your voice; the form says so, and says rules are added by telling your agent. Once saved, the message shows what you would say, with the reason to change and a Delete. Messages signed as the agent have none.
- **Settings** opens as a dialog over the page you are on: the checking model, the interface language and the appearance, and the a2h version.

Settings also has **Review and alignment**. It explains the original review rules and the four levels in plain words, shows the effective level for everyone, each role and each person, and lets you change a level with an optional reason. You can change the evidence window, minimum decisions, unchanged approval rate, maximum send-backs and routine sample percentage. Each scope shows approvals, unchanged and edited approvals, send-backs, positive and negative feedback, the unchanged rate and what is still needed before a looser level can be suggested. The change history records who changed a level, why and the counts at the time; automatic tightening stands out.

Command+K or Ctrl+K searches people, chats, tags and rules from anywhere; arrow keys move, Enter jumps, Escape closes.

The page sits on the window as a rounded panel. Its top bar has no title (the sidebar shows where you are): the button at its left folds the sidebar down to its icons, the arrows beside it go back and forward (say, after opening a rule from someone's page), and search and appearance are on the right. Every page uses the full width with the same margins. When a newer a2h is out, a slim note under the top bar says which version, what is new, and to tell your agent "Update a2h" (the web never updates by itself), with a link to the release notes; closing it hides it until the next version. On People and Rules, drag the line between the list and the details to make the list wider or narrower (or focus it and use the arrow keys; double-click resets it); the list always stays. New contact sits under the people list. The browser remembers the sidebar and the list width.

## A person's page

From top to bottom:

1. **Facts.** Relationship, how well you know them, how much they may know, and how messages to them are signed. Click any of them to edit. Signing has three choices: signed as the agent; sent as you, with the important ones shown to you first; and sent as you without review (below).
2. **Rules.** Every rule that applies to them, grouped by where it comes from: everyone, their language and familiarity, their role, tags and chats, and rules for them alone. Click a rule to change it where it is kept: the Rules page opens at that layer with the rule marked; a rule for them alone opens right here. Turn any rule off for this person alone, and turn it back on; for a rule to always follow, the page first says what turning it off means. Add a rule at any of their sources; the form shows how many people it will affect before you save.
3. **How to write to them.** The settings in effect (formality, length, emoji, quiet hours, ...), each with where it comes from; a setting that overrides wider ones says how many layers it overrides. Click a setting to change it, for this person alone or on the layer it comes from (the dialog says how many people that affects); a setting you set for them alone can be dropped again.
4. **How you usually talk to them.** A few things you have actually written to them. Messages sent as you follow these; add or remove them here.
   **How you reworded things** (when messages to them are sent as you, or you corrected some): each pair of what the agent wrote and what you would have said, the removed words struck through and the added ones highlighted (word by word, character by character in Chinese), with the reason, when, and where it came from (edited while checking it, corrected after sending, in a conversation). Delete one, or all of them after confirming. They stay on your computer only and help the agent write more like you.
5. **Try a message.** Type or paste a message to see whether it can go out (below). How this one is signed: their setting, or the other way for this message alone (signed by the agent, or in your voice; never "without review", which only their setting can say). How it will look follows the choice: signed by the agent it carries the footer and can use a message format; in your voice it is plain text, with no footer and no format. When messages to them are sent as you, it also says whether the message reads like you and flags agent-style writing (lists, bold, stock phrases).
6. **Accounts and chats.** Their accounts per platform, with the main one marked; identifiers are masked. The chats they are in, and whether they are a key member.

Under the facts, About them shows what else Edit keeps: other names, responsibilities and notes (only when there are some). Their rules fold away with a click on the heading, leaving a one-line count; the page remembers it. When a person has no title, organization or tags, their name sits level with the photo. Edit changes their name, title, role, familiarity, what they may know, notes and photo. While editing, the photo is a button: click it to pick a picture, or drop or paste one onto the header. A crop dialog follows (drag or arrow keys to move, a slider, + and − to zoom, with round previews at both sizes); the picture is saved as a 256 px square, so any size works, and the original is not kept. Remove photo takes it away. Edit also shows how messages to them are signed, with the same three choices as Signed on their page; a change there applies right away, and sending as you is confirmed with its risks first. Familiarity, what they may know and the 1-to-5 settings are picked on a scale: click a step, or use the arrow keys. Delete shows what goes with the contact before anything is removed; logged messages are kept.

A chat's page has the chat's own rules, trying a message to it, and its members.

![Rules for Dana Chen grouped by their source](images/ui-rules-en.png)

## Sending as you

Some people skip anything that reads like an agent wrote it. For them, choose Signed on their page (or a chat's page):

- **Signed as the agent**: messages say they come from your agent where the platform allows a footer.
- **Sent as you; important ones come to you first**: written the way you write to them, with no footer. Bad news, push-back, apologies, decisions, and anything about promises, money, people or sensitive topics come to you first.
- **Sent as you, without review**: the same, but sent without coming to you first.

Both ways of sending as you are confirmed first, with what changes. For "without review", the dialog also lists the rules that would still send their messages to you first (for example one on their role), each with a box to turn it off for them too. Rules marked "only when sending as you" on the Rules page apply only then.

## Settings: data

Settings has a Data section. **Export the rules** downloads the rules as a file (YAML, or JSON): people, chats, roles, tags, rules, settings, message formats and rule packs; not photos, voice examples or the message log. **Import rules** reads a rules file and first lists, in words, what it would add, change or delete; a file that turns on writing in your voice for someone says so prominently, and nothing changes until you confirm. A file that is too large or unreadable says why (with line numbers when it can). **Download a backup** saves everything, the message log, voice examples and photos included, but no keys; keep it yourself. **Restore a backup** shows when and by which a2h it was made and its counts next to the current data's, says it replaces all of the current data (a copy of which is saved first), and needs a tick before Restore; afterwards it says where the copy is and the pages show the restored data. A backup from a newer a2h asks you to update a2h first.

## Who you write to, and rule packs

a2h checks drafts for three kinds of readers: one person (direct messages), a group chat, or a public place such as your Twitter/X, WeChat Moments, Xiaohongshu or a WeChat official account. A public place has a platform and a note on who reads it, and fixed guardrails: only public information, posted as you, and it waits for your review unless you turn that off. Its platform is any name you give, and what that platform allows (Twitter's 280 characters, a title's length) is a rule you or your agent add on that platform; a2h presets none. A public draft is also checked for names from your address book and for internal links.

Work habits (lead with the conclusion, one ask at a time, no unconfirmed promises, quiet hours) are a rule pack, Work, attached to direct messages and group chats. Public posting is the Public posts pack. A pack is a set of rules and settings you attach where it belongs (to an audience or a tag), turn off, or make yourself. Detaching or turning off a pack with rules that must hold asks first and says how many people it affects.

## Message formats

A message format names the parts of a kind of message (a weekly report, an incident update) so the agent fills them in, and a2h sends them as a Feishu (Lark) card, Slack blocks or plain text. On the Rules page, Message formats lists them, built-in ones marked, each with where it is used; New format starts one with a title and a body.

- **A format's page.** Built-in formats are shown as they are (their parts, and a preview of their example); Copy to change makes your own copy. A format of your own is edited on the left: name and what it is for; its parts, each with a label, a kind (one line, a paragraph, a list, a question with options and a deadline, links, key–value pairs), required or not, and at most how many characters or items; dragged or moved up and down to reorder; the Feishu header color and which parts are folded; and the example the preview shows. On the right, a live preview, drawn like a Feishu card (colored header, Markdown blocks, folded panels, buttons), like a Slack message (header, sections, context) or as plain text; JSON shows the payload to copy. Changes show in the preview before they are saved.
- **Where it's used.** The places that pick it (all direct messages, group chats or public posts, a platform, a role, a tag, a chat, one person) and how many people that reaches; add a place or take one away. Messages written in your voice never use a format.
- **Delete** first lists the places still using it; they go back to plain text.

On a person's page and a chat's page, Message format shows the format in effect and where it comes from; click it to pick another, or none, for them alone or on that layer. When messages to them are sent as you, it says the format is not used. With a format, Try a message asks for the format's parts, one input each, marks a part's problem (too long, missing) under it, and previews how the message will look.

![A weekly report format and its Feishu card preview](images/ui-format-en.png)

## Conflicts and exceptions

Rules add up. When a group of people needs the opposite of a rule for everyone (everyone must not get passwords, the on-call engineers may), write the exception where it belongs: on their tag, role or chat, add the rule and mark which wider rule it is an exception to, or turn the wider rule off for that layer alone. When you add a rule that looks related to a wider rule still on there, the form asks whether to turn that one off for this layer. Deleting an exception asks whether to turn the wider rule back on. Rules that must hold ask before they are turned off, and say how many people it affects.

- On the Rules page, open the tag and add a rule such as "may send test-environment passwords". If it looks like it conflicts with a wider rule, the form says so: as it stands both apply and checks still block. Choose **Turn it off (exception)** to turn the wider rule off in this layer, or **Keep both**. You can also pick **Exception to** in the form yourself.
- Each role, tag and chat has **Exceptions in this layer**: the wider rules turned off there, each with **Turn back on**, and **Make an exception…** to turn one more off. Rules that must hold (must, don't bring up, you check it first) are confirmed first, naming who it affects.
- On a person's page, a rule turned off this way reads "Excepted by" the rule that replaced it, with a link to it. Deleting an exception rule can turn the wider rule back on in that layer at the same time.

## Trying a message

The answer comes in two steps, so you are never kept waiting:

1. **Hard rules, at once.** Limits, forbidden words, insults, promises, credentials and what the recipient may not know are checked by program. A failure highlights the words in your message and says how to fix it. "Don't send" means a rule that must hold failed; "Revise first" means a softer one did.
2. **Tone and judgment, when a checking model is set up.** The questions that need reading ("does it lead with the impact?", "does it belittle anyone?") go to the checking model. Until it answers, the result reads "Hard rules are fine; tone not judged yet", and it updates when the answer comes back.

Without a checking model the result stays "Hard rules are fine; tone not checked", with a link to Settings. The workbench never says "Good to send" before tone has been judged. When the message needs your look first, a note says why. Below the result, a short summary says how many rules were checked, how many items of tone were judged, and by whom.

![Trying a message: an insult is blocked and highlighted; tone is not judged once a must rule fails](images/ui-try-en.png)

## Settings

**Checking model** is what reads each message for tone and judgment, separate from whatever wrote it. Choose one of three kinds; each shows only its own fields:

- **Language model**: Anthropic or any OpenAI-compatible API, a model name and the environment variable that holds the key.
- **Decision model**: choose the provider. *Generic protocol* takes a decision service's address, model and key variable. *TypeSafe (Jev)* fills in model `jev-1.14.0` and address `https://api.typesafe.ai`; you give only the name of the variable that holds the key. Two sliders set when Jev decides by itself: *How sure before it passes* (0.65) and *How sure before it says no* (0.05); a scale shows the three zones, and what falls in between goes to a subagent to review. Back to the defaults resets them.
- **Your own command**: any program that reads the questions as JSON and writes the answers as JSON (see the [judge guide](judge.md)).

Save and try once stores the settings and asks the model one round of questions; the result says whether it works and how long it took. Try it asks again without saving.

When a judge answers only some items (TypeSafe leaves what it is not sure of open), Try a message says how many it judged and how many wait for a subagent to review, and Item by item lists each rule as passes, not right or to review, with the judge's reason (for Jev, its p). Who judged reads like `Jev · jev-1.14.0`, and `Jev · jev-1.14.0 + reviewed by a subagent` once a subagent has answered the rest. Turn off goes back to letting the agent's subagent judge. Only the name of the key's environment variable is stored, never the key.

**Language** follows the browser by default, or choose Simplified Chinese or English. **Appearance** is System, Light or Dark. The browser remembers both. Rules, guide lines and check suggestions keep the language of your policy.

## Setup review

`a2h setup review` (or `a2h ui --page setup`) opens People filtered to the people setup imported and has not confirmed. A bar at the top shows how many are confirmed and how many are guessed or still to ask. Guessed values carry a dashed mark; hover it for the evidence. Correct anyone on their page (your changes count as confirmed), or press Confirm all to accept every guess and tell the waiting agent you are done.

## You check it first

When a rule says a message needs your look first (messages to your boss, say), the agent checks the draft and asks you with `a2h approval request`. Each request is a card on To do: who it is for, why it needs your look (including the risks found in the text, such as bad news sent in your voice), the agent's note, and the text. A draft whose signature was changed for that message alone says so, with your words or that you picked it on the web.

![A draft waiting for approval, with the reason and proposed text](images/ui-approval-en.png)

- **Approve** lets the agent send it as it is.
- **Edit, then approve** lets you change the text first. The edited text is checked again against the same rules; if it fails (an insult, a limit, something they may not know), the card shows what failed, marked in the text, and the draft keeps waiting. Your approval counts as the tone check of your own edit. When messages to that person are sent as you, a note then says the edit is kept and the agent writes to them this way next time, with a link to How you reworded things.
- **Send back** needs a sentence on why, so the agent knows what to change.

When you edit and approve or send a draft back, **Do this every time** lets you write a one-sentence rule. The resulting proposal is shown immediately and takes effect only after you confirm it. To do also lists proposals still waiting for confirmation.

To do shows any suggestion to loosen one level with its supporting counts, the number of contacts represented and a button to accept it. Drafts that policy always requires you to review do not supply evidence for a suggestion. To do also calls out automatic tightening. Messages that went out without prior review appear under **Look after sending**: give a thumbs-up, or a thumbs-down with a reason, an optional better version and an optional rule proposal.

Decided lists what you already handled: approved, approved after editing (with the old and the new text), or sent back (with your reason), who decided when, and where: here on the page, on the command line, or in the conversation with your agent (with your words, when the agent recorded them). In Messages, a message signed differently for that one is marked in the list; its detail says which way and how it is normally signed, with your words or that you picked it on the web. In Messages, a message sent after approval shows who approved it, when, where, and whether the text was edited.

You can also decide in the conversation: the agent shows you the whole draft and why it needs your look, with a link to it; "send it", "change it to …" or "no, because …" is enough, and the agent records your answer as made in the conversation.

The workbench never sends anything itself; the agent waits for your answer (`a2h approval wait`) and sends.

## Build and verify

The compiled assets are checked in and embedded by Go, so a normal Go build or release uses them directly. For frontend changes, use Node.js 22.12 or newer and run:

```sh
make web
cd web
npx playwright install chromium
cd ..
make web-test
```

`make web` checks the gzip budget: at most 200,000 bytes of JavaScript for the first screen and 300,000 for all pages. Browser tests start the real Go CLI with a temporary database, in both languages and both themes, and run an accessibility check (axe, WCAG 2.1 AA) on each page they visit.

To regenerate the README and guide screenshots, build the current CLI and run the Playwright capture script from the repository root:

```sh
make build
cd web && npm ci && npx playwright install chromium && cd ..
node web/scripts/generate-screenshots.mjs
```

The script uses the fictional people in `examples/`, a temporary `A2H_HOME`, a local fake judge, and a 1360 × 900 light-theme Chromium viewport at device scale 1. It writes five views for each language to `docs/images/`: the person, their rules by source, a blocked draft, a waiting approval, and a message-format preview. Review the ten images and their sizes before committing them.
