# Building Policy Watch

This page is for developers and anyone who wants to build their own installers. For what the app does, see the [README](README.md).

## The model engine

`internal/llm` is the app's own inference engine, written in Go with AVX2 assembly and modeled on llama.cpp. It reads GGUF files, keeps weights in their quantized form, and computes with integer dot products. It is specialized for the model the app ships, Qwen3.5 2B, a hybrid of Gated DeltaNet (linear attention) layers and gated full-attention layers.

- **Loading.** The GGUF file is memory-mapped and its Q4_K, Q5_K and Q6_K weights are repacked in parallel into a layout the kernels can unpack with a few instructions. Loading takes under a second on the machine below.
- **x86-64 kernels.** AVX2/FMA assembly multiplies 4-bit to 6-bit weights by 8-bit activations and applies the quantization scales in the integer domain. Prompt processing runs four tokens through each unpacked weight block.
- **Portable kernels** (Apple Silicon and other CPUs). Go has no SIMD, so these pack four 16-bit lanes into each 64-bit word and get four multiply-adds from one integer multiply. They return bit-identical results to the reference code (`go test ./internal/llm`).
- **Engine.** Keeps several sequence states alive. The system prompt is processed once when the model loads; a follow-up question continues the conversation's existing state instead of re-reading the whole history.
- **Threads.** Prompt processing uses every logical core. Generation with the AVX2 kernels is limited by memory bandwidth and uses two-thirds of the physical cores; the portable kernels are limited by arithmetic and use all of them.

Measured with `go run ./cmd/pwllm -bench 512 -n 128` on an AMD Ryzen 9 7900X (12 cores), Qwen3.5 2B Q4_K_M:

| Kernels | Prompt processing | Generation |
|---|---|---|
| AVX2 (x86-64) | 276 tokens/s | 31 tokens/s |
| Portable, on the same CPU | 57 tokens/s | 16 tokens/s |

The portable numbers come from an x86 CPU. Apple Silicon's 64-bit multipliers and larger register file suit these kernels better, but they have not been timed on a Mac yet. `-portable` on `pwllm` (or `PW_KERNELS=portable` for the app) switches any machine to them.

## Building

### Windows installer

You need [Go](https://go.dev/dl/) 1.26 or newer, [Node.js](https://nodejs.org/) 22 or newer, and NSIS 3 (`winget install NSIS.NSIS`). The build script installs the Wails CLI (v2.17.1) if it is missing.

Double-click **build.bat** in this folder, or run it from a terminal. The window stays open at the end when you double-click it. In VS Code, **Terminal → Run Build Task** (Ctrl+Shift+B) runs the same build.

The installer is written to `dist\PolicyWatch-<version>-windows-setup.exe` (about 8 MB) next to a `.sha256` file. It leaves the model out: the app offers to download it (1.3 GB) the first time it is needed.

From a terminal, options go after it, such as a beta label:

```powershell
.\build.bat -Prerelease beta.3
```

`build.bat` runs `scripts\build-windows.ps1`, whose options are listed at its top. Add `-WithModel` (or run the task **Build Windows installer with the model**) for a 1.3 GB installer, `...-windows-setup-with-model.exe`, that works offline from the first run. That build downloads the model into `models\` and checks its SHA-256; later builds reuse it.

The installer puts the app (and the model, in a `-WithModel` build) in `Program Files\The Digital Commons Project\Policy Watch`, adds Start menu and desktop shortcuts, and installs the WebView2 runtime if Windows lacks it. Uninstalling removes the app and any bundled model and keeps your settings.

### macOS installer, with GitHub Actions

`.github/workflows/build-macos.yml` builds a universal app (Apple Silicon and Intel) with the model inside and packs it into a disk image: `PolicyWatch-<version>-macos-universal.dmg`. It needs macOS 12 or newer.

- Run it from the **Actions** tab (**macOS installer → Run workflow**); the disk image is attached to the run. Clear **Bundle the model** for a small image without it.
- Push a tag such as `v1.0.0` to also publish the disk image on a GitHub release. Release builds leave the model out (the app downloads it on first start); run the workflow by hand with **bundle_model** for a disk image that carries it.
- A tag with a pre-release label, such as `v1.0.0-beta.1`, makes the app call itself `1.0.0-beta.1` and names the disk image after it. If the workflow has to create the release (the tag was pushed before a release existed), it marks a labelled tag as a pre-release and a plain `v1.0.0` as a full release; a release you created by hand keeps its own setting. Build the matching Windows installer with `scripts\build-windows.ps1 -Prerelease beta.1`.
- Installed copies ask GitHub for the list of releases once a day and tell their user about a newer one that has an installer for their system (`.exe` or `.msi` for Windows, `.dmg` or `.pkg` for Mac). Only tags like `v1.2.0` or `v1.2.0-alpha.1`, `-beta.2`, `-rc.1` count; drafts and other labels, such as `v1.0.0-test`, are ignored. A beta hears of newer betas and full releases; a full release hears only of full releases unless its user turns on betas in Settings. The app only tells: people download and run the new installer themselves. A Mac copy is told once the release has its disk image, not before.

Without signing secrets the app is signed ad hoc, and people opening it the first time need to allow it under **System Settings → Privacy & Security → Open Anyway** (on macOS 14 and earlier, Control-click it and choose **Open**). To sign and notarize, add these repository secrets: `MACOS_CERTIFICATE` (a base64 Developer ID Application `.p12`), `MACOS_CERTIFICATE_PASSWORD`, optionally `MACOS_SIGN_IDENTITY`, and `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` for notarization.

On a private repository, a 1.3 GB artifact counts against the account's Actions storage; build without the model or publish through a tagged release if that limit is a problem.

## Code signing

Signed downloads open without "unknown publisher" warnings.

**Windows.** `scripts\build-windows.ps1` signs the app, the uninstaller and the setup program whenever `scripts\signing.json` exists. Copy `scripts\signing.example.json` and keep one of its three ways to sign; the file holds no passwords and is not committed.

- `azure`: Azure Artifact Signing (formerly Trusted Signing), with the account's endpoint, name and certificate profile. Install Microsoft's Artifact Signing client tools and sign in with `az login`, or set `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` and `AZURE_CLIENT_SECRET` for a service principal with the Certificate Profile Signer role.
- `certificate`: a code signing certificate from a certificate authority, in the Windows certificate store (its key on a hardware token or in a cloud key vault), by its SHA-1 thumbprint.
- `pfx`: a certificate file, to try a signed build with a test certificate; the password comes from an environment variable.

Every signature is time-stamped, so it stays valid after the certificate expires. Signing uses `signtool` from the Windows SDK. To check the settings:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1 -Check
```

Build releases with `-RequireSigning`, or the task **Build signed Windows installer for release**, which stops rather than produce an unsigned installer. `-NoSigning` skips signing for a quick local build.

**macOS.** With the secrets above, the workflow signs the app with the hardened runtime, signs the disk image, has Apple notarize it and staples the ticket to it.

## Development

- **Run in development (wails dev)** in VS Code's task list opens the app with hot reload; it is also served at http://localhost:34115. The task sets `WAILS_DEV_ALLOWED_HOSTS=wails.localhost`, which Wails 2.17's dev server needs to accept the app window's own requests.
- **Debug Policy Watch** (F5) builds the frontend and starts the Go side under the debugger.
- `go test ./internal/...` runs the unit tests. With `PW_MODEL` set to the model's path, `go test ./internal/llm -v` also checks the engine against the real model and reports kernel speeds; `PW_LIVE=1 go test ./internal/sources -run TestLiveRefresh -v` reads the live sources.
- `go run ./cmd/pwllm -m models/Qwen3.5-2B-Q4_K_M.gguf -p "..."` runs the model from the command line.
- The version shown in the app and in installer names comes from `productVersion` in `wails.json`.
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
