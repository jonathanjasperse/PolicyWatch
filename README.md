# Policy Watch

A desktop app from **The Digital Commons Project** that follows the laws and
policies being made for your state and the federal government, explains them in
plain language with an AI model that runs on your own computer, and helps you
write to the people who represent you.

![The policy feed](docs/screenshots/02-feed.png)

## What it does

- **Policy feed.** Bills and newly enacted laws from Congress, final and
  proposed federal rules, executive orders, notices that concern your state,
  your state legislature's bills, and your governor's announcements, gathered
  from official public sources into one list you can filter and search.
- **Plain-language summaries.** One click summarizes a bill or rule from its
  official text: what it does, who it affects, how it could harm people, and
  what happens next.
- **Policy chat.** Ask about one policy or about everything the app is
  following. Answers cite the documents they draw on, so you can check them.
- **Your representatives.** Your two senators from your state; add a street
  address to find your member of the House and your state legislators. Each
  state legislator has a profile: offices, leadership role, committee seats,
  and the bills they sponsor and how they voted.
- **Following.** Follow any state legislator, and choose whether to see the
  bills they sponsor, the bills they co-sponsor and how they vote. Follow
  topics such as housing or health care, or a word of your own. Saved bills
  are read again for new actions and roll-call votes. Each bill shows its
  sponsors, its roll calls (marking your own legislators and those you follow)
  and its history.
- **Your city or town and county.** The address lookup also finds your city or
  town and county. Where the council publishes its legislation through
  Legistar, as Boston's does, you can follow its ordinances and orders and see
  its members. Local news or agenda feeds can be added and marked as local.
- **Massachusetts Legislature, no key needed.** In Massachusetts the feed reads
  malegislature.gov directly: new laws with their full text, committee
  hearings coming up and the bills on their agendas, and the bills the
  Legislature has on your city or town (home rule petitions and other local
  bills), which also show under Local.
- **Demand change from your representative.** Pick a position, add your own
  words, let the local model draft the letter, then open it in your mail app,
  send it through your own mail server, or paste it into a member's contact
  form (the app copies it and opens the form).

Everything about the model runs locally. Nothing you ask is sent anywhere.

## Screenshots

| | |
|---|---|
| ![Welcome](docs/screenshots/01-welcome.png) | ![Policy feed](docs/screenshots/02-feed.png) |
| Choosing a state on first run | The feed for California and the federal government |
| ![Summary](docs/screenshots/04-summary.png) | ![Asking about a bill](docs/screenshots/05-ask-about-policy.png) |
| A bill summarized by the local model | Asking a question about that bill |
| ![Representatives](docs/screenshots/06-representatives.png) | ![Demand change](docs/screenshots/07-demand-change.png) |
| Representatives for an address | Writing to them about the bill |
| ![Drafted letter](docs/screenshots/08-demand-ai-draft.png) | ![Policy chat](docs/screenshots/10-chat-answer.png) |
| A letter drafted by the local model | Policy chat with cited sources |
| ![Sources](docs/screenshots/11-sources.png) | ![Settings](docs/screenshots/12-settings.png) |
| Built-in and custom sources | The local model and other settings |

## Sources

| Source | What it provides | Key needed |
|---|---|---|
| [Federal Register API](https://www.federalregister.gov/developers/documentation/api/v1) | Final and proposed rules, executive orders and other presidential documents, notices that name your state | No |
| [GovInfo](https://www.govinfo.gov/rss) | New bill versions and public laws from Congress, with full text | No |
| [Open States](https://open.pluralpolicy.com/) API (Plural Policy) | Bills in your state legislature, with sponsors, votes and history; the bills of legislators you follow outside Massachusetts | Yes, free: Sources → Open States walks you through it |
| [Open States legislator files](https://open.pluralpolicy.com/data/) | Your state legislators, their contact details and offices (public domain, CC0) | No |
| [Open States committee files](https://github.com/openstates/people) | State legislative committees and their members (CC0) | No |
| [Massachusetts Legislature API](https://malegislature.gov/api) | New Massachusetts laws (session laws) with their text; committee hearings and their agendas; bills about your city or town; the bills of the legislators you follow, with sponsors, roll-call votes and history; members' leadership roles and State House offices | No |
| [Legistar](https://webapi.legistar.com/) (Granicus) | Legislation and members of the city and county councils that publish there | No |
| Governor newsrooms | Announcements and executive orders (California, Texas and Arizona built in) | No |
| [congress-legislators](https://github.com/unitedstates/congress-legislators) | Members of Congress and their contact pages | No |
| [U.S. Census Geocoder](https://geocoding.geo.census.gov/) and [TIGERweb maps](https://tigerweb.geo.census.gov/) | Congressional and state legislative districts for an address, on the lines of the members now in office | No |
| Your own | Any RSS or Atom feed, or a web page to watch for new links | — |

The app reads sources at a polite pace (one request at a time per site, with
pauses) and honors each site's robots.txt. It checks for new items when it
starts and every two hours while it is open.

## Privacy

- The model runs on your computer. Questions, summaries and drafted letters are
  never sent to an AI service.
- The app contacts the sources above to download public documents.
- When you look up representatives, your address goes only to the U.S. Census
  Bureau: its geocoder finds your districts, and while newly drawn district
  lines are not yet in effect, its map service is asked for your current
  districts at the address's location. The app then downloads your state's
  whole legislator list from Open States and finds your districts in it on
  your computer, so Open States never sees your address.
- To find your city or town council, the app asks Legistar whether a council
  named after your city or town publishes there. Legistar receives the place
  name, never your address.
- In Massachusetts, malegislature.gov receives the name of your city or town,
  to list the bills about it, never your address.
- Email leaves only when you choose: through your own mail app, or through the
  mail server you configure in Settings.
- There is no account, analytics or telemetry. Settings, saved policies and
  chats are stored in `%APPDATA%\PolicyWatch` on Windows and
  `~/Library/Application Support/PolicyWatch` on macOS.

## The model runner

`internal/llm` is the app's own inference engine, written in Go with AVX2
assembly and modeled on llama.cpp: it reads GGUF files, keeps weights in their
quantized form, and computes with integer dot products. It is specialized for
the model the app ships, Qwen3.5 2B, a hybrid of Gated DeltaNet (linear
attention) layers and gated full-attention layers.

- **Loading.** The GGUF file is memory-mapped and its Q4_K, Q5_K and Q6_K
  weights are repacked in parallel into a layout the kernels can unpack with a
  few instructions. Loading takes under a second on the machine below.
- **x86-64 kernels.** AVX2/FMA assembly multiplies 4-bit to 6-bit weights by
  8-bit activations and applies the quantization scales in the integer domain.
  Prompt processing runs four tokens through each unpacked weight block.
- **Portable kernels** (Apple Silicon and other CPUs). Go has no SIMD, so these
  pack four 16-bit lanes into each 64-bit word and get four multiply-adds from
  one integer multiply. They return bit-identical results to the reference
  code (`go test ./internal/llm`).
- **Engine.** Keeps several sequence states alive. The system prompt is
  processed once when the model loads; a follow-up question continues the
  conversation's existing state instead of re-reading the whole history.
- **Threads.** Prompt processing uses every logical core. Generation with the
  AVX2 kernels is limited by memory bandwidth and uses two-thirds of the
  physical cores; the portable kernels are limited by arithmetic and use all of
  them.

Measured with `go run ./cmd/pwllm -bench 512 -n 128` on an AMD Ryzen 9 7900X
(12 cores), Qwen3.5 2B Q4_K_M:

| Kernels | Prompt processing | Generation |
|---|---|---|
| AVX2 (x86-64) | 276 tokens/s | 31 tokens/s |
| Portable, on the same CPU | 57 tokens/s | 16 tokens/s |

The portable numbers come from an x86 CPU; Apple Silicon's 64-bit multipliers
and larger register file suit these kernels better, but they have not been
timed on a Mac yet. `-portable` on `pwllm` (or `PW_KERNELS=portable` for the
app) switches any machine to them.

## Building

### Windows installer, from VS Code

You need [Go](https://go.dev/dl/) 1.26 or newer, [Node.js](https://nodejs.org/)
22 or newer, and NSIS 3 (`winget install NSIS.NSIS`). The build script installs
the Wails CLI (v2.17.1) if it is missing.

1. Open this folder in VS Code.
2. **Terminal → Run Build Task** (Ctrl+Shift+B), which runs
   **Build Windows installer (dist)**.

The installer is written to
`dist\PolicyWatch-<version>-windows-setup.exe` (about 8 MB) next to a
`.sha256` file. It leaves the model out: the app offers to download it
(1.3 GB) the first time it is needed.

The same build from a terminal:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1
```

Add `-WithModel` (or run the task **Build Windows installer with the
model**) for a 1.3 GB installer, `...-windows-setup-with-model.exe`, that
works offline from the first run. That build downloads the model into
`models\` and checks its SHA-256; later builds reuse it.

The installer puts the app (and the model, in a `-WithModel` build) in
`Program Files\The Digital Commons Project\Policy Watch`, adds Start menu
and desktop shortcuts, and installs the WebView2 runtime if Windows lacks it.
Uninstalling removes the app and any bundled model and keeps your settings.

### macOS installer, with GitHub Actions

`.github/workflows/build-macos.yml` builds a universal app (Apple Silicon and
Intel) with the model inside and packs it into a disk image:
`PolicyWatch-<version>-macos-universal.dmg`. It needs macOS 12 or newer.

- Run it from the **Actions** tab (**macOS installer → Run workflow**); the
  disk image is attached to the run. Clear **Bundle the model** for a small
  image without it.
- Push a tag such as `v1.0.0` to also publish the disk image on a GitHub
  release.

Without signing secrets the app is signed ad hoc, and people opening it the
first time need to allow it under **System Settings → Privacy & Security →
Open Anyway** (on macOS 14 and earlier, Control-click it and choose **Open**). To sign and notarize,
add these repository secrets: `MACOS_CERTIFICATE` (a base64 Developer ID
Application `.p12`), `MACOS_CERTIFICATE_PASSWORD`, optionally
`MACOS_SIGN_IDENTITY`, and `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD`
for notarization.

On a private repository, a 1.3 GB artifact counts against the account's Actions
storage; build without the model or publish through a tagged release if that
limit is a problem.

### Code signing

Signed downloads open without "unknown publisher" warnings.

**Windows.** `scripts\build-windows.ps1` signs the app, the uninstaller and the
setup program whenever `scripts\signing.json` exists. Copy
`scripts\signing.example.json` and keep one of its three ways to sign; the file
holds no passwords and is not committed.

- `azure`: Azure Artifact Signing (formerly Trusted Signing), with the
  account's endpoint, name and certificate profile. Install Microsoft's
  Artifact Signing client tools and sign in with `az login`, or set
  `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` and `AZURE_CLIENT_SECRET` for a service
  principal with the Certificate Profile Signer role.
- `certificate`: a code signing certificate from a certificate authority, in
  the Windows certificate store (its key on a hardware token or in a cloud key
  vault), by its SHA-1 thumbprint.
- `pfx`: a certificate file, to try a signed build with a test certificate;
  the password comes from an environment variable.

Every signature is time-stamped, so it stays valid after the certificate
expires. Signing uses `signtool` from the Windows SDK. To check the settings:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1 -Check
```

Build releases with `-RequireSigning`, or the task **Build signed Windows
installer for release**, which stops rather than produce an unsigned
installer. `-NoSigning` skips signing for a quick local build.

**macOS.** With the secrets above, the workflow signs the app with the
hardened runtime, signs the disk image, has Apple notarize it and staples the
ticket to it.

### Development

- **Run in development (wails dev)** in VS Code's task list opens the app with
  hot reload; it is also served at http://localhost:34115. The task sets
  `WAILS_DEV_ALLOWED_HOSTS=wails.localhost`, which Wails 2.17's dev server needs
  to accept the app window's own requests.
- **Debug Policy Watch** (F5) builds the frontend and starts the Go side
  under the debugger.
- `go test ./internal/...` runs the unit tests. With `PW_MODEL` set to the
  model's path, `go test ./internal/llm -v` also checks the engine against the
  real model and reports kernel speeds; `PW_LIVE=1 go test ./internal/sources
  -run TestLiveRefresh -v` reads the live sources.
- `go run ./cmd/pwllm -m models/Qwen3.5-2B-Q4_K_M.gguf -p "..."` runs the model
  from the command line.
- The version shown in the app and in installer names comes from
  `productVersion` in `wails.json`.
- `go run ./scripts/icongen` redraws the app icon and the installer artwork.

## Project layout

```
app.go, main.go            Wails app: bindings, events, window
internal/llm               model runner (GGUF, kernels, tokenizer, engine)
internal/assistant         summaries, policy chat, letter drafting
internal/sources           source readers, feed parsing, refresh
internal/policy            local policy store and search
internal/reps              representatives and district lookup
internal/mail              mailto links and SMTP
internal/modelmgr          finding, downloading and verifying the model
internal/config            settings
frontend/                  React + TypeScript interface (Vite)
build/                     icons, Windows installer script, macOS Info.plist
scripts/build-windows.ps1  Windows installer build
cmd/pwllm                  runner command line
```

## Limitations

- State bills need a free Open States API key; Sources walks you through
  getting one and tests it. Without it, the app still shows federal items,
  Federal Register documents that name your state, governor announcements where
  a feed is built in, and your state legislators.
- State legislators are matched to your districts by name. A seat that is
  vacant, or whose new member Open States has not added yet, is listed as
  missing; New Hampshire's floterial House districts are not shown.
- After an election the Census geocoder already uses the newly drawn district
  lines. Until the winners take office, the app uses the lines of the members
  serving now: the current Congress's until January 3, and each state's until
  its new legislators are sworn in. Open States can take weeks to list newly
  sworn-in state legislators; for three months after a state's swearing-in the
  app says so.
- Governor feeds are built in for California, Texas and Arizona. Other states'
  newsrooms can be added under Sources.
- Following legislators works without a key in Massachusetts, whose
  legislature publishes an open API. In other states their bills and votes
  come from Open States and need its free key.
- Only roll-call votes name how each member voted; voice votes do not.
  Committee rosters come from Open States and can lag behind changes.
- In Massachusetts, a legislator's votes appear only for the bills Policy
  Watch has loaded (their own bills and the bills you save), because the
  Legislature's roll-call records do not name the bill voted on.
- City and town councils are found only when they publish through Legistar.
  Many do not, Newton, Massachusetts among them; their news or agenda feeds can
  be added under Sources and marked as local. Links to a place's article on
  Wikipedia open in your browser.
- A 2-billion-parameter model makes mistakes. Summaries and answers link to the
  official text; check it before relying on them.
- Documents published only as PDF are summarized from their abstracts.
- Members of Congress accept email only through forms on their websites, so for
  them the app copies your letter and opens the form.

## Credits

Built by The Digital Commons Project. The bundled model is
[Qwen3.5 2B](https://huggingface.co/Qwen) by the Qwen team, in the
[GGUF conversion by Unsloth](https://huggingface.co/unsloth/Qwen3.5-2B-GGUF);
licensed under Apache 2.0. The app is built with [Wails](https://wails.io/),
React and Vite, and uses the Oswald, Public Sans, IBM Plex Mono and
UnifrakturMaguntia typefaces (SIL Open Font License). [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt)
lists every bundled component with its license text; regenerate it after
changing dependencies with `sh scripts/third-party-notices.sh` (after a build).

## License

Policy Watch is free, open-source software, licensed under the
[Apache License, Version 2.0](LICENSE). Copyright 2026 The Digital Commons
Project; see [NOTICE](NOTICE).

## Disclaimer

Policy Watch is not legal advice. Its summaries, answers and draft letters are
written by a language model and can be wrong or incomplete; check the official
text before relying on them. It is not affiliated with or endorsed by any
government body, and it is provided as is, without warranty. Read the full
notice in [DISCLAIMER.txt](DISCLAIMER.txt).
