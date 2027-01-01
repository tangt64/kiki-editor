# KIKI Editor · ke 1.2.0-beta.11

[한국어](README.md) · English

Standalone terminal editor for Linux amd64. The installer needs a Linux shell, `flock`, and `sha256sum`.

~~~sh
sha256sum -c KIKI-Editor-ke-1.2.0-beta.11-SHA256SUMS.txt
mkdir -p ke-1.2.0-beta.11
tar -xzf KIKI-Editor-ke-1.2.0-beta.11-linux-amd64.tar.gz -C ke-1.2.0-beta.11
cd ke-1.2.0-beta.11
sh install-ke.sh install ./ke
"$HOME/.local/bin/ke" ./example.txt
~~~

Extract the next version into a separate directory and use `sh install-ke.sh update ./ke`. Use `sh install-ke.sh rollback` to restore the previous executable. Keep projects outside the extracted directory. To choose an install directory, pass it as the final argument. For rollback with a custom directory, pass an empty string as the binary argument.

Use F1 for help, F7 for AI, and F10 to exit. Use F2 to submit the prompt or review criteria. Include changes, press F12 for final review, and press F2 to approve and save. Configure your own OpenAI-compatible endpoint using `KIKI_URL`, `KIKI_MODEL`, optional `KIKI_REVIEW_MODEL`, and `KIKI_KEY` if required. F11 opens session settings. Check the files selected for transmission before submitting.

### ke history shortcuts in the beta.7 release

Press F8 in an unmodified file. During review press F1 then F8, or Ctrl+J. F8 alone still compares changes during review.

- Use Left/Right to change blocks and Up/Down to scroll. Choose the explanation level with F3. Press F2 to write a question and F2 to send the before/after block and up to three recent exchanges.
- F6 requests a new proposal for one file. It sends the full file and up to three exchanges, plus the original request and candidate during review. Review and approve the new proposal before saving.
- F4 searches project history. Enter opens the selected result. F5 refreshes. F7 toggles plain-text storage. F9 deletes a saved conversation. Confirm changes with uppercase Y or cancel with Esc.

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


### pytest cases and saved runs

In beta.11, press **F1 → F6** during a review in `ke` to open the Python test scope. Enter one file path per line and press **F4** to collect pytest cases. Toggle cases with **Space** and run the selection with **F2**, or press **F6** to run the full suite. Press **Enter** on a failing result to open its source line.

Press **F5** to open run history, mark the baseline with **F3**, then press **F2** on a different run to compare. Web and Desktop also let you select two runs under **보관한 검사 결과 비교** (Compare saved runs). Saving the review keeps up to ten recent results. Restored runs remain historical evidence. Run tests again against the current candidate.
