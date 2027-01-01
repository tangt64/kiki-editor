# KIKI Editor Desktop Beta 1.2.0-beta.10

[한국어](README.md) · English

This beta targets Ubuntu 24.04 x64 and requires GTK 3 and WebKitGTK 4.1. Launch it from an X11 or Wayland desktop session. For Korean input, configure the IBus Hangul engine in your desktop session.

~~~sh
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0
sha256sum -c --ignore-missing KIKI-Editor-Desktop-1.2.0-beta.10-SHA256SUMS.txt
mkdir -p kiki-desktop-beta
tar -xzf KIKI-Editor-Desktop-1.2.0-beta.10-linux-amd64.tar.gz -C kiki-desktop-beta
cd kiki-desktop-beta
./install-desktop-linux.sh install
"$HOME/.local/bin/kiki-desktop" -desktop "$PWD/example.txt"
~~~

Run `./install-desktop-linux.sh update` from the newer package. Use `./install-desktop-linux.sh rollback` to restore the previous release. The installer adds a **KIKI Editor (Beta)** desktop entry.

### Shared local history in the beta.7 release

Open the **same project folder** with the same user and settings directory in Web, Desktop and ke. Opening one file directly creates a separate workspace. Enable history to persist approved changes.

In Web and Desktop, open **AI 이력** or press Ctrl+Shift+H. Refresh to see other clients’ replies. Each new answer identifies the client and explanation level. If another window updated the conversation first, refresh and ask again. To move between operating systems, export JSON under **보관 및 백업**, enable history in the destination project and import the backup there. Keep this plain-text file outside source control. An import never modifies source files or grants approval.

Back up your projects and settings before rollback. Older versions can discard client labels and the preferred explanation level when writing history.

### Resume an unapproved review

Use the same local project folder, account and settings directory. Choose **문답과 함께 보관** in Web or Desktop to save the proposal and conversation in slot 1 for seven days. The project menu offers five slots for 1, 7 or 30 days. Choose **검토 복구** and **블록 문답 열기** to continue in another window.

In ke, open F1 → F5 and select a slot with the arrow keys. F2 saves, Enter resumes, F5 compares and F7 requests a fresh review during editing. Resuming clears previous decisions and verdicts. Check the model assessment and actual execution results separately. Files change only after final approval.

Temporary storage is off by default. Opting in saves original code, proposals, requests, check records and conversations as plain text. Avoid storing sensitive material. Approval or discard clears the temporary copy. Enable approved history separately to retain conversations after approval.

Close all windows and back up the project and the entire settings directory before rollback. Defaults are `%AppData%\kiki-editor` on Windows and `~/.config/kiki-editor` on Linux. Use your configured path if different. Approved history exports omit pending conversations. Beta.5 cannot read a beta.6 review saved with questions. Do not delete it. Set `KIKI_CONFIG_HOME` to a separate empty folder during rollback. After updating again, close the app and switch back to the original settings directory. If damaged, keep the current directory separately and restore a known-good backup. Compare any externally modified source before reviewing it again.

## Guided fixes in beta.7

- In Web or Desktop, select a change block and choose **힌트 받기** (Get a hint). On confirmation, the first request sends the before and after code, language and one failing test name if available. The next two hints require no further model requests.
- Choose **직접 고치기** (Edit directly), then rerun isolated checks and request another AI review. In `ke`, press F1 → F4 during review, then F2 for hints or F3 to edit. Checking pending code requires `-tools` in a trusted project and a supported isolation environment.
- Choose **문답과 함께 보관** (Save with Q&A) to resume hints and conversations in the same local project across Web, Desktop and `ke`. The editor stores the review as plain text in your settings directory. Recheck results and block selections after restoring. Files remain unchanged until you approve.

Beta.6 cannot restore beta.7 hints. Use a separate empty settings directory during rollback.

## Python project tests

Open a trusted project folder with `-tools`. In Web or Desktop, choose the imported modules and `test_*.py` files under **Python 프로젝트 테스트** (Python project tests), then select **Python unittest 실행** (Run Python unittest). In `ke`, press F1 → F4 → F6 during review, enter one relative path per line and press F2.

Open a failure location to inspect the relevant source line. Append a test ID such as `[test_value.Cases.test_value]` to a requirement to compare its model verdict with the test result. Rerun the suite and review again after editing or restoring a proposal.

The editor accepts up to 16 files totaling 128 KiB and 64 tests. A separate Python worker and rootless Podman on Linux are required. On Windows, run the worker in WSL. See `tools/python/README.md` for setup.

### Shared testing and pytest in beta.9

Administrators can enable testing for each shared project. Select `unittest` or `pytest`, apply the file scope and save the review. Reopening a saved review restores its runner and file selection and shows the previous result. Run the suite again to check the current candidate. See `tools/python/README.md` for worker setup.
