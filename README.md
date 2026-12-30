# KIKI Editor

[Primary repository](https://git.vlab.dustbox.kr/dustbox/kiki-editor) · [Project site](https://tangt64.github.io/kiki-editor/) · [Release notes](releases/v1.2.0-beta.6.md)

KIKI Editor is a Go-based code editor built around a review-first workflow for coding with language models. The browser editor, terminal UI, and desktop app share the same review engine. You can edit directly, ask a model for changes, inspect the proposed diff, and choose what to save.

The primary repository is [dustbox/kiki-editor on Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor). Download [v1.2.0-beta.6 on Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor/releases/tag/v1.2.0-beta.6) or [GitHub](https://github.com/tangt64/kiki-editor/releases/tag/v1.2.0-beta.6). Choose [Web for Windows x64 or Linux amd64](COMMUNITY.en.md), [ke for Linux amd64](KE.en.md), [Desktop for Windows x64](DESKTOP.en.md) or [Desktop for Ubuntu 24.04 x64](DESKTOP-LINUX.en.md). Verify the archive against the SHA-256 list for your package.

## Review workflow

1. Open a file or project and select the files to include in the model request.
2. Describe the change. The editor streams the proposal and presents the diff for review.
3. Include or exclude change blocks. Use requirement checks and isolated build and test results to assess the proposal.
4. Review the assembled result and explicitly approve it to save. Discarded proposals leave the original files intact.

The project map provides source search and static dependency references. Model assessments and actual execution results are displayed separately. If an external change conflicts with a saved proposal, the editor preserves the current source and keeps the conflicting proposal available for review.

## AI code history

Select **AI 질문** during review to ask about a proposed block. Choose a beginner, intermediate or advanced explanation. Each question sends the selected before/after code, up to three recent exchanges and your question to the configured model. Review decisions and approval stay under your control.

Enable **이 프로젝트의 AI 코드 이력 저장** to keep approved blocks, prompts and conversations in your private settings directory. History is off by default. It stores plain text for up to 100 blocks per workspace, 24 questions per block and 8 MiB total. To resume a pending conversation later, explicitly save it with the review. Use **삭제** to delete a saved thread.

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

The default image is `localhost/kiki-editor:1.2.0-beta.6`. On first setup, enter a password of at least 12 bytes when prompted. Open [http://127.0.0.1:8190/](http://127.0.0.1:8190/) and sign in with user `demo` and project `demo`. The server port is bound to the host loopback interface. Run `bash podman.sh stop` to stop the container. Account and project data persist under `~/.local/share/kiki-editor` by default. See the [Podman deployment guide](PODMAN.md) for port, storage, and model settings.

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

### Shared local history in the beta.6 release

Open the **same project folder** with the same user and settings directory in Web, Desktop and ke. Opening one file directly creates a separate workspace. Enable history to persist approved changes. Pending conversations have a separate, opt-in save option.

### Resume a pending review (v1.2.0-beta.6)

1. In Web or Desktop, choose **문답과 함께 보관** to save the current proposal and conversation in slot 1 for seven days. The review manager offers five slots and retention periods of 1, 7 or 30 days. The original code, candidate, prompts, check records and questions are stored as plain text in your settings directory outside the project. Avoid saving sensitive material.
2. Reopen the same project and choose **검토 복구**, then **블록 문답 열기**. In ke, use F1 → F5, select a slot with the arrow keys, then use F2 to save for seven days, Enter to resume or F5 to refresh and compare. During review, F1 → F8 opens the conversation and F7 starts a fresh review.
3. Restoring a proposal clears previous decisions and verdicts. It does not send code to a model or execute commands. Compare again if the source or the saved review has changed. Select the blocks, inspect the final result and explicitly approve to write the file. Approval or discard removes the temporary copy. Enable approved history separately to keep the conversation after approval.

In Web and Desktop, open **AI 이력** or press Ctrl+Shift+H. Refresh to see other clients’ replies. Each new answer identifies the client and explanation level. If another window updated the conversation first, refresh and ask again. To move between operating systems, export JSON under **보관 및 백업**, enable history in the destination project and import the backup there. Keep this plain-text file outside source control. An import never modifies source files or grants approval.

Close all windows and back up the project and the entire settings directory before rollback. Defaults are `%AppData%\kiki-editor` on Windows and `~/.config/kiki-editor` on Linux. Use your configured path if different. Approved history exports omit pending conversations. Beta.5 cannot read a beta.6 review saved with questions. Do not delete it. Set `KIKI_CONFIG_HOME` to a separate empty folder during rollback. After updating again, close the app and switch back to the original settings directory. If damaged, keep the current directory separately and restore a known-good backup. Compare any externally modified source before reviewing it again.

### ke history shortcuts in the beta.6 release

Press F8 in an unmodified file. During review press F1 then F8, or Ctrl+J. F8 alone still compares changes during review.

- Use Left/Right to change blocks and Up/Down to scroll. Choose the explanation level with F3. Press F2 to write a question and F2 to send the before/after block and up to three recent exchanges.
- F6 requests a new proposal for one file. It sends the full file and up to three exchanges, plus the original request and candidate during review. Review and approve the new proposal before saving.
- F4 searches project history. Enter opens the selected result. F5 refreshes. F7 toggles plain-text storage. F9 deletes a saved conversation. Confirm changes with uppercase Y or cancel with Esc.

Back up your projects and settings before rollback. Older versions can discard client labels and the preferred explanation level when writing history.
