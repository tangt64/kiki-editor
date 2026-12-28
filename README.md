# KIKI Editor

[Primary repository](https://git.vlab.dustbox.kr/dustbox/kiki-editor) · [Downloads](https://tangt64.github.io/kiki-editor/) · [Release notes](releases/v1.2.0-beta.2.md)

The primary repository for KIKI Editor is [dustbox/kiki-editor on Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor). This GitHub repository remains public. Get community packages and checksums from the [Gitea beta release](https://git.vlab.dustbox.kr/dustbox/kiki-editor/releases/tag/community-v1.2.0-beta.2).

KIKI Editor is a Go-based code editor built around a review-first workflow for coding with language models. The browser editor, terminal UI, and desktop app share the same review engine. You can edit directly, ask a model for changes, inspect the proposed diff, and choose what to save.

The tagged [v1.0.1 release](https://github.com/tangt64/kiki-editor/releases/tag/v1.0.1) provides the web editor. The [v1.1.0 release](https://github.com/tangt64/kiki-editor/releases/tag/v1.1.0) provides the standalone terminal editor for Linux amd64. See the [terminal setup guide](KE.en.md). The [v1.2.0-beta.1 release](https://github.com/tangt64/kiki-editor/releases/tag/v1.2.0-beta.1) provides a [Windows x64 desktop beta package](DESKTOP.en.md). The latest desktop release, [v1.2.0-beta.2](https://github.com/tangt64/kiki-editor/releases/tag/v1.2.0-beta.2), provides the [Ubuntu 24.04 x64 desktop beta](DESKTOP-LINUX.en.md).

## Review workflow

1. Open a file or project and select the files to include in the model request.
2. Describe the change. The editor streams the proposal and presents the diff for review.
3. Include or exclude change blocks. Use requirement checks and isolated build and test results to assess the proposal.
4. Review the assembled result and explicitly approve it to save. Discarded proposals leave the original files intact.

The project map provides source search and static dependency references. Model assessments and actual execution results are displayed separately. If an external change conflicts with a saved proposal, the editor preserves the current source and keeps the conflicting proposal available for review.

## Run locally

### Browser editor

Use a prebuilt executable from the matching release or build from source. With Node.js and the Go version specified in [go.mod](go.mod), run:

~~~sh
npm ci
npm run build
go build -o kiki .
./kiki -gui ./example.txt
~~~

On Windows, build with `go build -o kiki-web.exe .` and run `.\kiki-web.exe -gui .\example.txt`. Open the session URL printed in the terminal. The default local session binds to loopback. Keep the full session URL private.

For a Windows web package, run `.\setup.ps1 -Web -Action Install` from the extracted directory. Use `Update` or `Rollback` for subsequent changes. Linux web archives can be extracted into separate versioned directories.

### Terminal editor on Linux

The product name is KIKI Editor and the command is `ke`. Install the packaged binary with its companion checksum:

~~~sh
sh install-ke.sh install ./dist/linux-amd64/ke
ke .
~~~

Use `update` with a new binary or `sh install-ke.sh rollback` to restore the previous executable. The terminal UI uses F1–F12 for primary actions and Ctrl shortcuts as alternatives.

### Desktop app

- **Windows:** build the development package with `build-desktop.ps1`, then run its `setup.ps1 -Action Install`. The app uses WebView2. The installer supports `Update`, `Rollback`, and a workspace-only `-TestInstall` option.
- **Linux:** build the package with `bash desktop/linux/build.sh` on a system with GTK3 and WebKitGTK development libraries. Run `bash install-desktop-linux.sh install` from the generated package. The installer accepts an optional absolute prefix and supports `update`, `rollback`, and `remove`.

Installer rollback restores app binaries. Keep projects and settings outside package directories.

## Model and tool access

Set `KIKI_URL` to an OpenAI-compatible Chat Completions endpoint and `KIKI_MODEL` to the configured model name. If needed, supply `KIKI_KEY` through your environment or the supported credential store. `KIKI_REVIEW_MODEL` can select a separate reviewer. Check the selected file list before sending a request and keep keys out of source control.

Launch a trusted local project with `-tools` to use supported build and run actions. Pending proposals go through isolated verification. SSH and deployment profiles are optional. Remote files and deployment actions use the relevant connection, target, and approval checks. KIKI Editor runs independently of Terminal Lab and supports optional integration for configured workspaces.

## Releases

Download packages and SHA-256 checksums from the [primary Gitea release](https://git.vlab.dustbox.kr/dustbox/kiki-editor/releases/tag/community-v1.2.0-beta.2). The [GitHub releases page](https://github.com/tangt64/kiki-editor/releases) hosts earlier public releases.
