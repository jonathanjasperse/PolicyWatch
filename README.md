# Policy Watch

Policy Watch keeps an eye on the laws and rules being made for your state and the federal government, so you don't have to. It explains them in plain language and helps you contact the people who represent you.

It's a free desktop app from **The Digital Commons Project**. The AI that does the explaining runs on your own computer, and your questions never leave it.

![The policy feed](docs/screenshots/02-feed.png)

## What it does

- **One feed for everything.** New bills and laws from Congress, federal rules and executive orders, your state legislature, and your governor's announcements. Filter it or search it.
- **Plain-language summaries.** Open any bill or rule to see what it does, who it affects, how it could cause harm, and what happens next.
- **Ask questions.** Ask about one policy or about everything the app is following. Answers point to the documents they came from, so you can check them.
- **Find your representatives.** Enter your street address to see your two U.S. senators, your member of the U.S. House, and your state legislators. Each legislator has a profile with their offices, committees, bills and votes.
- **Follow what matters to you.** Follow a state legislator, a topic like housing or health care, or any word you choose. Saved bills are checked again for new actions and roll-call votes.
- **Your local council.** If your city or county publishes its legislation through Legistar, a system many councils use, you can follow its ordinances and see its members.
- **Write to your representative.** Pick a position, add your own words, and let the app draft a letter. Then open it in your email app, send it through your own mail server, or paste it into a contact form.

## Screenshots

| | |
|---|---|
| ![A bill summarized](docs/screenshots/04-summary.png) | ![Representatives for an address](docs/screenshots/06-representatives.png) |
| A bill, summarized in plain language | Your representatives, found by address |
| ![A letter drafted by the app](docs/screenshots/08-demand-ai-draft.png) | ![Policy chat with sources](docs/screenshots/10-chat-answer.png) |
| A letter drafted for you | Asking questions, with sources |

## Getting started

1. Install the app the way you would any other program.
2. Open it and choose your state.
3. Optional: add a free [Open States](https://open.pluralpolicy.com/) key to see state bills. The app's **Sources** page walks you through getting one.

You don't need any accounts or keys to start. Without a key you still see federal items, federal rules that mention your state, governor announcements where they're built in, and your state legislators. State bills need the key. Massachusetts doesn't.

The AI model isn't in the installer. The first time it's needed, the app offers to download it (about 1.3 GB).

## Where the information comes from

Everything comes from official public sources:

- **Congress:** [GovInfo](https://www.govinfo.gov/rss) for bill text and new laws, and [congress-legislators](https://github.com/unitedstates/congress-legislators) for members and their contact pages.
- **Federal rules and presidential documents:** the [Federal Register](https://www.federalregister.gov/developers/documentation/api/v1), including notices that mention your state.
- **Your state legislature:** [Open States](https://open.pluralpolicy.com/) for most states, with legislators' contact details from its [public data](https://open.pluralpolicy.com/data/). Massachusetts is read directly from [malegislature.gov](https://malegislature.gov/api).
- **Governors:** official newsrooms. California, Texas and Arizona are built in; you can add others.
- **Cities and counties:** [Legistar](https://webapi.legistar.com/) for councils that publish there, plus any news or agenda feeds you add and mark as local.
- **Addresses and districts:** the [U.S. Census Bureau](https://geocoding.geo.census.gov/).
- **Your own:** any RSS or Atom feed, or a web page you want watched for new links.

The app reads each site slowly, one request at a time, and follows each site's robots.txt rules. It checks for new items when it starts and every two hours while it's open.

## Privacy

- **The AI runs on your computer.** Questions, summaries and drafted letters are never sent to an AI service.
- **Your address goes only to the U.S. Census Bureau,** which finds your districts. The app then downloads your state's full legislator list from Open States and matches your districts on your computer, so Open States never sees your address.
- **Only place names go elsewhere.** To find your local council or the bills about your town, the app sends the town's name to Legistar or, in Massachusetts, to malegislature.gov. Never your address.
- **Checking for new versions** asks GitHub once a day for the list of Policy Watch releases. Nothing about you is sent. You can turn it off in Settings, under Updates.
- **Email leaves only when you send it,** through your own mail app or a mail server you set up in Settings.
- **No accounts, analytics or tracking.** Your settings, saved policies and chats stay on your computer, in `%APPDATA%\PolicyWatch` on Windows or `~/Library/Application Support/PolicyWatch` on a Mac.

## Good to know

- **The AI can be wrong.** It's a small model with 2 billion parameters. Its summaries and answers link to the official text, so check that before you rely on them.
- **Massachusetts needs no key.** The app reads malegislature.gov directly. It covers new laws, committee hearings, and search across every bill of the session, about 12,000 in all.
- **Votes.** Only roll-call votes show how each member voted; voice votes don't name anyone. In Massachusetts, a legislator's votes appear only for bills the app has loaded: their own bills and the ones you save.
- **Not every council is on Legistar.** Many cities and towns, Newton, Massachusetts among them, don't publish there. Add their news or agenda feeds under Sources and mark them as local.
- **Some documents are PDFs only.** The app summarizes those from their abstracts.
- **Members of Congress** accept email only through their websites, so for them the app copies your letter and opens the form.
- **New legislators take time to appear.** Open States can take weeks to list newly sworn-in legislators, so a seat may show as missing for a while. For a few months after a swearing-in, the app says so.
- **Governor feeds** are built in only for California, Texas and Arizona.

## For developers

The app is written in Go and React, and the AI engine lives in `internal/llm`.

- **Build an installer:** double-click `build.bat` for the Windows installer in `dist`, or run the macOS workflow on GitHub. Windows needs [Go](https://go.dev/dl/) 1.26 or newer, [Node.js](https://nodejs.org/) 22 or newer, and NSIS 3.
- **Tests:** `go test ./internal/...`
- **Everything else:** the model engine, code signing, development tasks and project layout are in [BUILDING.md](BUILDING.md).

## Credits and license

Built by The Digital Commons Project. The AI model is [Qwen3.5 2B](https://huggingface.co/Qwen) by the Qwen team, in the [GGUF conversion by Unsloth](https://huggingface.co/unsloth/Qwen3.5-2B-GGUF), under the Apache 2.0 license. The app is built with [Wails](https://wails.io/), React and Vite. [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) lists every bundled component and its license.

Policy Watch is free, open-source software under the [Apache License, Version 2.0](LICENSE). Copyright 2026 The Digital Commons Project. See [NOTICE](NOTICE).

## Disclaimer

Policy Watch is not legal advice. Its summaries, answers and draft letters are written by an AI and can be wrong or incomplete, so check the official text before relying on them. It is not affiliated with or endorsed by any government body, and it comes without warranty. The full notice is in [DISCLAIMER.txt](DISCLAIMER.txt).
