<div align="center">

# mlflow-tui

## 🧪 Fast, keyboard-driven terminal UI for browsing MLflow runs 🔍

</div>

<div align="center">

![Go](https://img.shields.io/badge/Made%20with%20Go-00ADD8.svg?style=for-the-badge&logo=go&logoColor=white)
![Bubble Tea](https://img.shields.io/badge/Built%20with%20Bubble%20Tea-FF5F87.svg?style=for-the-badge)

</div>

<div align="center">

![Go version](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![MLflow](https://img.shields.io/badge/MLflow-2.x%20%7C%203.x-0194E2?style=flat-square&logo=mlflow&logoColor=white)
![Auth](https://img.shields.io/badge/Auth-AWS%20Cognito-FF9900?style=flat-square&logo=amazonaws&logoColor=white)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Linux-arm64%20%7C%20x86__64-informational?style=flat-square)

</div>

<img alt="mlflow-tui: runs of an experiment with metrics, start time and model URI" src="assets/screenshots/runs.png">

## Overview

`mlflow-tui` is a read-only, full-screen terminal client for an MLflow tracking server. It signs in
to AWS Cognito as soon as it starts, keeps the token for the session, and lets you move through
experiments, runs, details and artifacts without leaving the keyboard — then copy a run's
`runs:/<run_id>/<model>` URI with a single key.

> [!NOTE]
> All screenshots use generated demo data.

## ✨ Features

- **One tab per experiment** – every active experiment gets a tab; runs load only when you open it.
- **Fast by default** – runs are fetched 50 at a time and the next page loads as you scroll toward
  the end, so even experiments with thousands of runs open instantly.
- **Runs table** – status, run name, the metrics you choose (by default Ultralytics' `mAP50-95`,
  `mAP50`, `precision`, `recall`), start time and model URI.
- **Fits any terminal** – the run name takes all spare width; on narrow terminals the model URI
  shrinks first, the start time drops to date only, then metric columns hide from the right.
- **Correct model URIs** – resolved from MLflow 3 logged models (`runs:/<run_id>/<model name>`),
  falling back to the MLflow 2 `mlflow.log-model.history` tag. `y` copies it.
- **Server-side sort** – `s` cycles the sort column, `S` flips direction; newest first by default.
- **Vim keybindings**, mouse clicks and scrolling, and a floating help overlay on `?`.

**Fuzzy filter** – `/` matches run names as a subsequence (`rfdtr` → `rfdetr-base-…`). The filter
runs on the server, so pagination stays correct. Paste a `runs:/…` URI or a run ID to jump to that
run. Add date tokens to filter by start time, alone or with a name (`/rfdtr 7d`):

| Token | Runs started |
|---|---|
| `24h`, `7d`, `2w` | in the last 24 hours / 7 days / 2 weeks |
| `today`, `yesterday` | on that day |
| `2026-12-05` | on that day |
| `>2026-12-01`, `>=2026-12-01` | after / on or after that day |
| `<2026-12-10`, `<=2026-12-10` | before / on or before that day |

Several date tokens combine (`>=2026-12-01 <2026-12-10`).

<img alt="Runs filtered with the fuzzy query rfdtr" src="assets/screenshots/filter.png">

**Wide run names** – names are cut at 32 characters to keep the table compact; `space` widens the
column to fit, and `space` again narrows it:

<img alt="Run name column widened, runs sorted by mAP" src="assets/screenshots/expanded.png">

**Run details** – `enter` (or a click) opens overview, registered models, metrics, params and tags.
`/` searches inside the details, highlighting matches; `n`/`N` jump between them:

<img alt="Run details with search matches highlighted" src="assets/screenshots/details.png">

**Artifacts** – `a` browses the run's artifact tree and previews text files (up to 256 KB) and
images (PNG, JPEG, GIF up to 10 MB), drawn with the Kitty graphics protocol in kitty, Ghostty and Rex,
iTerm2 images in iTerm2 and WezTerm, or Sixel elsewhere. Inside tmux, images need
`set -g allow-passthrough on`; terminals that can't draw pictures show a hint instead:

<img alt="Artifact preview of a training config" src="assets/screenshots/artifacts-preview.png" width="60%">

**Help** – `?` lists every keybinding:

<img alt="Floating help overlay with all keybindings" src="assets/screenshots/help.png">

## ⚡️ Requirements

- An MLflow tracking server (2.x or 3.x) behind AWS Cognito, with an app client that allows
  `USER_PASSWORD_AUTH`.
- Go 1.27+ only to build from source (or `nix develop`, which provides it).
- Artifact preview uses the server's `/get-artifact` route, so it needs the server to proxy
  artifacts (`mlflow server --serve-artifacts`, the default since MLflow 2).

## 💻 Installation

### Homebrew (macOS)

```sh
brew install mgierada/tap/mlflow-tui
```

### Install script (macOS, Linux)

Downloads the latest release for your OS and architecture, verifies its checksum and installs it
to `/usr/local/bin` (or `~/.local/bin` when that is not writable):

```sh
curl -fsSL https://raw.githubusercontent.com/mgierada/mlflow-tui/main/install.sh | sh
```

Pin a version or choose the directory with `VERSION` and `INSTALL_DIR`:

```sh
curl -fsSL https://raw.githubusercontent.com/mgierada/mlflow-tui/main/install.sh \
  | VERSION=v0.1.0 INSTALL_DIR="$HOME/bin" sh
```

### Prebuilt binaries

Download a `tar.gz` for `darwin`/`linux` and `amd64`/`arm64` from the
[releases page](https://github.com/mgierada/mlflow-tui/releases), check it against
`checksums.txt`, and put `mlflow-tui` on your `PATH`.

### With Go

```sh
go install github.com/mgierada/mlflow-tui/cmd/mlflow-tui@latest
```

or from a clone:

```sh
make build   # binary: bin/mlflow-tui
```

With Nix, `nix develop` gives a shell with Go and the linters.

Check the installed version with `mlflow-tui --version`.

## 🚀 Usage

Set the environment (or put it in a `.env` file in the working directory), then run:

```sh
mlflow-tui
# or
make run
```

The app opens full screen, authenticates, and shows the first experiment. If sign-in fails, the
error is shown with `r` to retry.

### ⚙️ Configuration

Read from the environment; a `.env` file in the working directory fills in anything not already
set.

| Variable | Required | Description |
|---|---|---|
| `MLFLOW_TRACKING_URI` | yes | Tracking server URL |
| `MLFLOW_COGNITO_USERNAME` | yes | Cognito user |
| `MLFLOW_COGNITO_PASSWORD` | yes | Cognito password |
| `MLFLOW_CLIENT_ID` | yes | Cognito app client ID |
| `MLFLOW_CLIENT_SECRET` | no | App client secret; `SECRET_HASH` is sent when set |
| `MLFLOW_AWS_REGION` | yes | Region of the user pool |
| `MLFLOW_USER_POOL_ID` | no | Not needed by `USER_PASSWORD_AUTH`; accepted for compatibility |
| `MLFLOW_COGNITO_ENDPOINT` | no | Override the Cognito IDP URL (e.g. a VPC endpoint) |
| `MLFLOW_TUI_TOKEN_TYPE` | no | Bearer token to send: `id` (default) or `access` |
| `MLFLOW_TUI_METRICS` | no | Metric keys for the table, comma separated. Default `metrics/mAP50-95B,metrics/mAP50B,metrics/precisionB,metrics/recallB` (headers drop the `metrics/` prefix and `B` suffix) |
| `MLFLOW_TUI_MODEL_PATH` | no | Model path used when a run has no logged model. Default `a_model` |
| `MLFLOW_TUI_PAGE_SIZE` | no | Runs per request. Default `50` |

> [!TIP]
> The token is fetched once at startup and fetched again shortly before it expires, so long
> sessions keep working.

## ⌨️ Keybindings

| Key | Action |
|---|---|
| `j` / `k`, `↓` / `↑` | Move down / up |
| `ctrl+d` / `ctrl+u` | Half page down / up |
| `gg` / `G` | Top / bottom (loads more runs) |
| `L` / `H`, `tab` / `shift+tab`, `]` / `[` | Next / previous experiment |
| `/` | Filter runs by fuzzy name, `runs:/` URI or date tokens; in details, search the details |
| `esc` | Clear filter or search, or go back |
| `s` / `S` | Cycle sort column / flip direction |
| `space` | Toggle wide run name column |
| `enter`, `l`, click | Open run details, folder or file |
| `n` / `N` | Next / previous search match in details |
| `a` | Artifacts of the selected run |
| `h`, `-` | Parent folder in artifacts |
| `esc`, `q`, `-` | Back from details / artifacts |
| `y` | Copy model URI |
| `r` | Refresh |
| `?` | Toggle help |
| `q`, `ctrl+c` | Quit |

## 🛠️ Development

```sh
make test     # go test ./...
make vet      # gofmt check + go vet
make cover    # tests with coverage
make vuln     # govulncheck
```

### Releasing

Pushing a `v*` tag runs `.github/workflows/release.yml`: `make vet` and `make test` first, then
[GoReleaser](https://goreleaser.com) builds the binaries, publishes a GitHub release with
checksums and a changelog, and updates the cask in
[`mgierada/homebrew-tap`](https://github.com/mgierada/homebrew-tap).

```sh
git tag v0.1.0 && git push origin v0.1.0
```

`make release-check` validates the config and `make snapshot` builds the archives into `dist/`
locally without publishing.

Layout:

```
cmd/mlflow-tui     entry point
internal/config    environment loading
internal/auth      Cognito token provider (InitiateAuth, cached, refreshed before expiry)
internal/mlflow    read-only REST client and filter building
internal/ui        Bubble Tea app: runs table, details, artifacts, help
```
