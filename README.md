# KIKI Editor

[한국어](README.ko.md) · English

[Primary repository on Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor) · [GitHub mirror](https://github.com/tangt64/kiki-editor) · [Project site](https://tangt64.github.io/kiki-editor/)

KIKI Editor is a code editor for the browser, terminal (`ke`) and desktop. All three use the same Go review engine. Write code yourself or ask a language model for a change, compare the changes block by block and approve what you want to save. You can edit without a model.

## Downloads and quick start

Get the **v1.2.0-beta.11 public beta** and SHA-256 checksums from [Gitea](https://git.vlab.dustbox.kr/dustbox/kiki-editor/releases/tag/v1.2.0-beta.11) or [GitHub](https://github.com/tangt64/kiki-editor/releases/tag/v1.2.0-beta.11).

Compare the archive’s SHA-256 with the matching package checksum list. Extract it into a new folder and run the commands below from that folder. Use PowerShell on Windows.

| Product | Requirements | Run or install |
|---|---|---|
| Web | Windows x64 | `.\kiki-web.exe -gui .\example.txt` |
| Web | Linux amd64 | `./kiki -gui ./example.txt` |
| Terminal (`ke`) | Linux amd64, `flock`, `sha256sum` | Run `sh install-ke.sh install ./ke`, then `"$HOME/.local/bin/ke" ./example.txt` |
| Desktop | Windows x64, WebView2 | Run `.\setup.ps1 -Action Install`, then open **KIKI Editor** from the Start menu |
| Desktop | Ubuntu 24.04 x64, GTK 3, WebKitGTK 4.1 | Run `bash install-desktop-linux.sh install`, then open **KIKI Editor (Beta)** |

Web listens on the loopback interface by default. Open the full session URL printed in the terminal. Keep it private because it contains an access key. To open a project, replace the example file path with the path to a folder.

[Web](COMMUNITY.en.md) · [Terminal](KE.en.md) · [Windows desktop](DESKTOP.en.md) · [Linux desktop](DESKTOP-LINUX.en.md) · [Release notes](releases/v1.2.0-beta.11.md)

## Review workflow

1. Open a file or project and select the files to include in the model request.
2. Describe the change. For example, ask the model to add an exclamation mark to the end of the first line in `example.txt`. Compare the proposal with the original.
3. Select **AI 질문** (Ask AI) to ask about a block, then include or exclude each change. Use requirement checks and isolated build and test results to assess the proposal.
4. Review the assembled result and explicitly approve it to save. Discarded proposals leave the original files intact.

The project map provides source search and static dependency references. Model assessments and actual execution results are displayed separately. If an external change conflicts with a saved proposal, the editor preserves the current source and keeps the conflicting proposal available for review.

## Model and tool access

Before launching the editor, set `KIKI_URL` to the full OpenAI-compatible Chat Completions endpoint (for example, `https://example.org/v1/chat/completions`) and `KIKI_MODEL` to the model name configured on that server. Use `KIKI_KEY` if the server requires authentication. The reviewer uses `KIKI_MODEL` unless you set `KIKI_REVIEW_MODEL`. Keep keys out of source control.

Launch a trusted project with `-tools` to use build and run actions. Checking pending changes requires a supported isolation environment. SSH and deployment actions require their own connections and permissions. Integration with Terminal Lab is optional.

## Updates and rollback

Close the app and back up your projects and settings first. Installer rollback restores the application binaries. Keep your projects and settings outside the package directory.

- To install Web on Windows, run `.\setup.ps1 -Web -Action Install`. For both Windows packages, replace `Install` with `Update` in the new package or `Rollback` to restore the previous version. Keep `-Web` for Web.
- For Web on Linux, extract each release into a separate directory and switch the path you run.
- For `ke`, run `sh install-ke.sh update ./ke` from the new package or `sh install-ke.sh rollback`. Keep `ke.sha256` alongside `ke`.
- For Linux Desktop, run `bash install-desktop-linux.sh update` or `bash install-desktop-linux.sh rollback`.

## Recover local web drafts

With browser storage enabled, the local web editor can reconnect for eight hours after authentication. Encrypted drafts marked **초안 보관됨** (Draft saved) can be recovered for eight hours after their last save. Use the same browser profile, project path, port, settings directory and tool permissions after a restart. A server restart clears running jobs and unsaved reviews. Select **문답과 함께 보관** (Save with Q&A) before closing to keep the proposal and conversation.

## AI code history

Select **AI 질문** during review to ask about a proposed block. Choose a beginner, intermediate or advanced explanation. The editor sends your question, the selected block before and after the change, and up to three recent exchanges to the configured model. Review decisions and approval stay under your control.

Enable **이 프로젝트의 AI 코드 이력 저장** (Save AI code history for this project) to keep approved blocks, prompts and conversations in your private settings directory. History is off by default. It stores plain text for up to 100 blocks per workspace, 24 questions per block and 8 MiB total. To resume a pending conversation later, explicitly save it with the review. Use **삭제** (Delete) to delete a saved thread.

Reopen the file and click the **✦ AI** marker or **AI 이력** (AI history) to continue. If the file has changed, use the saved diff in the history panel. Local Git projects also show the HEAD revision at approval and recent file commits. Shared servers require the project permission `send_to_model` for model requests.

### Search and back up history

- **현재 파일** (Current file) links a saved change to an exact, unique block of lines after code moves. In a project opened as a folder, open a renamed file and confirm the suggested link if the old path has disappeared. A single-file workspace has its own history.
- **프로젝트 검색** (Project search) searches accessible filenames, prompts, questions and answers. Expand **타임라인** (Timeline) to see the available generation, revision, conversation and save events. Older records have fewer events.
- Use a learning prompt or type a question, then send it. To ask for a change after a reply, type an instruction and select **대화로 수정 제안** (Propose a change from this conversation). Confirm the file and up to three exchanges. Pending reviews also send the original request and candidate. The new proposal needs fresh review and approval. Only one target file is supported.
- **보관 및 백업** (Retention and backup) can expire history 7, 30 or 90 days after approval. Expiration runs on access and when changing the setting. By default there is no time limit. Export only the accessible files’ history. A plain-text JSON backup can include private code. Store it outside source control. Detection of sensitive text is best effort. Enable history before importing. Restore skips duplicate and expired records and never restores approval or overwrites project files. The backup limit is 7 MiB.

### Shared local history

Open the **same project folder** in Web, Desktop and `ke` using the same user account and settings directory. Opening one file directly creates a separate workspace. Enable history to persist approved changes. Pending conversations have a separate, opt-in save option.

### Resume a pending review

1. In Web or Desktop, choose **문답과 함께 보관** to save the current proposal and conversation in slot 1 for seven days. The review manager offers five slots and retention periods of 1, 7 or 30 days. The original code, candidate, prompts, check records and questions are stored as plain text in your settings directory outside the project. Avoid saving sensitive material.
2. Reopen the same project and choose **검토 복구** (Restore review), then **블록 문답 열기** (Open block Q&A). In ke, use F1 → F5, select a slot with the arrow keys, then use F2 to save for seven days, Enter to resume or F5 to refresh and compare. During review, F1 → F8 opens the conversation and F7 starts a fresh review.
3. Restoring a proposal clears previous decisions and verdicts. It does not send code to a model or execute commands. Compare again if the source or the saved review has changed. Select the blocks, inspect the final result and explicitly approve to write the file. Approval or discard removes the temporary copy. Enable approved history separately to keep the conversation after approval.

In Web and Desktop, open **AI 이력** or press Ctrl+Shift+H. Refresh to see other clients’ replies. Each new answer shows which app and explanation level were used. If another window updated the conversation first, refresh and ask again. To move between operating systems, export JSON under **보관 및 백업**, enable history in the destination project and import the backup there. Keep this plain-text file outside source control. An import never modifies source files or grants approval.

### Before rolling back

Back up projects and settings before rolling back to beta.10. Rerun Python tests after upgrading again.

Close all windows and back up the project and the entire settings directory before rollback. Defaults are `%AppData%\kiki-editor` on Windows and `~/.config/kiki-editor` on Linux. Use your configured path if different. Approved history exports omit pending conversations.

Older versions may drop timeline events, retention settings, client labels or the preferred explanation level when writing history. Beta.6 cannot restore hints saved by beta.7. Beta.5 cannot read a beta.6 review saved with questions. Do not delete it. Set `KIKI_CONFIG_HOME` to a separate empty folder during rollback. After updating again, close the app and switch back to the original settings directory. If damaged, keep the current directory separately and restore a known-good backup. Compare any externally modified source before reviewing it again.

### ke history shortcuts

With no unsaved edits, press F8 to open AI history. With unsaved edits, F8 opens a review of your changes. During review, use F1 → F8 or Ctrl+J for questions and F8 alone to switch comparison views.

- Use Left/Right to change blocks and Up/Down to scroll. Choose the explanation level with F3. Press F2 to write a question and F2 to send the before/after block and up to three recent exchanges.
- F6 requests a new proposal for one file. It sends the full file and up to three exchanges, plus the original request and candidate during review. Review and approve the new proposal before saving.
- F4 searches project history. Enter opens the selected result. F5 refreshes. F7 toggles plain-text storage. F9 deletes a saved conversation. Confirm changes with uppercase Y or cancel with Esc.

## Build from source

From the repository root, use Node.js and the Go version specified in [go.mod](go.mod). The checked-out source may differ from the packaged release.

~~~sh
npm ci
npm run build
go build -o kiki .
./kiki -gui ./example.txt
~~~

On Windows, replace the last two commands with `go build -o kiki-web.exe .` and `.\kiki-web.exe -gui .\example.txt`.

To build the Linux desktop package, run `bash desktop/linux/build.sh` with the GTK 3 and WebKitGTK development libraries installed. The installer accepts an absolute installation prefix and supports `remove`.

## Shared web editor with Podman

On Linux, configure rootless Podman and run these commands from the repository root as a regular user. Run `init` only on first setup.

~~~sh
bash podman.sh build
bash podman.sh init
bash podman.sh run
bash podman.sh check
~~~

Enter a password of at least 12 bytes when prompted. Open the [local web editor](http://127.0.0.1:8190/) and enter `demo` for both the user and the project. By default, the port binds to host loopback only. Run `bash podman.sh stop` to stop the container. Accounts and projects persist under `~/.local/share/kiki-editor` by default. See the [Podman deployment guide](PODMAN.md) for port, storage and model settings.

## Guided fixes in beta.7

Select a pending block and choose **Get a hint** (힌트 받기). On confirmation, the editor sends the block before and after the change, its language and one failing test name if available. The model selects a topic. The editor reveals up to three questions from a local list. Only the first step contacts the model.

Choose **Edit directly** (직접 고치기) to create a new candidate. The editor clears earlier verdicts and labels hints carried over from the same location. Opt in to saving the review with Q&A to resume the hints in the same local workspace. Run isolated tests and request another model review after restoring. A connection failure or timeout can be retried on the same candidate. Check the selected blocks and explicitly approve the final result to write files.

In the terminal, open **F1 → F4** during review. Use **F2** for hints, **F3** to edit, **F2** in the editor to submit the revision and **F6** in the hint panel for isolated checks. Checks require `-tools` in a trusted project and a supported isolation environment. Use **F7** in review to reassess the requirements.

## Python project tests

Open a trusted project folder with `-tools`. In Web or Desktop, choose the imported modules and `test_*.py` files under **Python 프로젝트 테스트** (Python project tests), then select **Python unittest 실행** (Run Python unittest). In `ke`, press F1 → F4 → F6 during review, enter one relative path per line and press F2.

Open a failure location to inspect the relevant source line. Append a test ID such as `[test_value.Cases.test_value]` to a requirement to compare its model verdict with the test result. Rerun the suite and review again after editing or restoring a proposal.

The editor accepts up to 16 files totaling 128 KiB and 64 tests. A separate Python worker and rootless Podman on Linux are required. On Windows, run the worker in WSL. See [Python worker setup](tools/python/README.md) for setup.

#In beta.11, press **F1 → F6** during a review in `ke` to open the Python test scope. Enter one file path per line and press **F4** to collect pytest cases. Toggle cases with **Space** and run the selection with **F2**, or press **F6** to run the full suite. Press **Enter** on a failing result to open its source line.

Press **F5** to open run history, mark the baseline with **F3**, then press **F2** on a different run to compare. Web and Desktop also let you select two runs under **보관한 검사 결과 비교** (Compare saved runs). Saving the review keeps up to ten recent results. Restored runs remain historical evidence. Run tests again against the current candidate.

## Shared testing and pinned pytest profiles

Administrators can enable testing for each shared project. Select `unittest` or `pytest`, apply the file scope and save the review. Reopening a saved review restores its runner and file selection and shows the previous result. Run the suite again to check the current candidate. See [Python worker setup](tools/python/README.md) for worker setup.

In beta.10 an administrator can assign a profile that pins a local image ID and the installed package versions. Web and Desktop can collect a test list, select individual cases and compare the previous and current results. Rerun collection after editing the candidate, scope or profile. An unexecuted case appears as such in the comparison.

## Review evidence

Web shows model wait times and cached verdicts. Choose **AI 새로 검토** (Review again) to request a fresh verdict. For supported Korean rules about a single Python function, the editor can suggest boundary tests. Review the expected values before applying the draft. Isolated Python execution requires a separately configured shared server worker. Passing these examples does not guarantee that callers still work after a function rename.
