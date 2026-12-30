# KIKI Editor

[Primary repository](https://git.vlab.dustbox.kr/dustbox/kiki-editor) · [Project site](https://tangt64.github.io/kiki-editor/) · [Release notes](releases/v1.2.0-beta.4.md)

KIKI Editor is a Go-based code editor built around a review-first workflow for coding with language models. The browser editor, terminal UI, and desktop app share the same review engine. You can edit directly, ask a model for changes, inspect the proposed diff, and choose what to save.

The primary repository is [dustbox/kiki-editor on Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor). Get the [v1.2.0-beta.4 web beta](https://git.vlab.dustbox.kr/dustbox/kiki-editor/releases/tag/v1.2.0-beta.4) for Windows x64 or Linux amd64. The [v1.1.0 release](https://github.com/tangt64/kiki-editor/releases/tag/v1.1.0) provides the standalone terminal editor for Linux amd64. See the [terminal setup guide](KE.en.md). The [v1.2.0-beta.1 release](https://github.com/tangt64/kiki-editor/releases/tag/v1.2.0-beta.1) provides a [Windows x64 desktop beta package](DESKTOP.en.md). The latest desktop release, [v1.2.0-beta.2](https://github.com/tangt64/kiki-editor/releases/tag/v1.2.0-beta.2), provides the [Ubuntu 24.04 x64 desktop beta](DESKTOP-LINUX.en.md).

## Review workflow

1. Open a file or project and select the files to include in the model request.
2. Describe the change. The editor streams the proposal and presents the diff for review.
3. Include or exclude change blocks. Use requirement checks and isolated build and test results to assess the proposal.
4. Review the assembled result and explicitly approve it to save. Discarded proposals leave the original files intact.

The project map provides source search and static dependency references. Model assessments and actual execution results are displayed separately. If an external change conflicts with a saved proposal, the editor preserves the current source and keeps the conflicting proposal available for review.

## AI code history

Select **AI 질문** during review to ask about a proposed block. Choose a beginner, intermediate or advanced explanation. Each question sends the selected before/after code, up to three recent exchanges and your question to the configured model. Review decisions and approval stay under your control.

Enable **이 프로젝트의 AI 코드 이력 저장** to keep approved blocks, prompts and conversations in your private settings directory. History is off by default. It stores plain text for up to 100 blocks per workspace, 24 questions per block and 8 MiB total. Pending conversations last for the current review session. Use **삭제** to delete a saved thread.

Reopen the file and click the **✦ AI** marker or **AI 이력** to continue. If the file has changed, use the saved diff in the history panel. Local Git projects also show the HEAD revision at approval and recent file commits. Shared servers require the project permission `send_to_model` for model requests.

### History tools in beta.4

- **현재 파일** links a saved change to an exact, unique block of lines after code moves. In a project opened as a folder, open a renamed file and confirm the suggested link if the old path has disappeared. A single-file workspace has its own history.
- **프로젝트 검색** searches accessible filenames, prompts, questions and answers. Expand **타임라인** to see the available generation, revision, conversation and save events. Older records have fewer events.
- Use a learning prompt or type a question, then send it. To ask for a change after a reply, type an instruction and select **대화로 수정 제안**. Confirm the file and up to three exchanges. Pending reviews also send the original request and candidate. The new proposal needs fresh review and approval. Only one target file is supported.
- **보관 및 백업** can expire history 7, 30 or 90 days after approval. Expiration runs on access and when changing the setting. By default there is no time limit. Export only the accessible files’ history. A plain-text JSON backup can include private code. Store it outside source control. Detection of sensitive text is best effort. Enable history before importing. Restore skips duplicate and expired records and never restores approval or overwrites project files. The backup limit is 7 MiB.

Back up your projects and settings before rolling back. Writing history in beta.3 can discard timeline events and retention settings introduced in beta.4.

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

### Shared web editor with Podman

On Linux, run these commands from a clone of this repository as a regular user with rootless Podman configured. The build downloads base images and dependencies, compiles the web assets and Go executable, and checks the executable version.

~~~sh
bash podman.sh build
bash podman.sh init
bash podman.sh run
bash podman.sh check
~~~

The default image is `localhost/kiki-editor:1.2.0-beta.4`. On first setup, enter a password of at least 12 bytes when prompted. Open [http://127.0.0.1:8190/](http://127.0.0.1:8190/) and sign in with user `demo` and project `demo`. The server port is bound to the host loopback interface. Run `bash podman.sh stop` to stop the container. Account and project data persist under `~/.local/share/kiki-editor` by default. See the [Podman deployment guide](PODMAN.md) for port, storage, and model settings.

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

Download packages and SHA-256 checksums from [Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor/releases) or [GitHub](https://github.com/tangt64/kiki-editor/releases).
