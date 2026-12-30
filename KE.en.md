# KIKI Editor · ke 1.2.0-beta.5

[한국어](README.md) · English

Standalone terminal editor for Linux amd64. The installer needs a Linux shell, `flock`, and `sha256sum`.

~~~sh
sha256sum -c KIKI-Editor-ke-1.2.0-beta.5-SHA256SUMS.txt
mkdir -p ke-1.2.0-beta.5
tar -xzf KIKI-Editor-ke-1.2.0-beta.5-linux-amd64.tar.gz -C ke-1.2.0-beta.5
cd ke-1.2.0-beta.5
sh install-ke.sh install ./ke
"$HOME/.local/bin/ke" ./example.txt
~~~

Extract the next version into a separate directory and use `sh install-ke.sh update ./ke`. Use `sh install-ke.sh rollback` to restore the previous executable. Keep projects outside the extracted directory. To choose an install directory, pass it as the final argument. For rollback with a custom directory, pass an empty string as the binary argument.

Use F1 for help, F7 for AI, and F10 to exit. Use F2 to submit the prompt or review criteria. Include changes, press F12 for final review, and press F2 to approve and save. Configure your own OpenAI-compatible endpoint using `KIKI_URL`, `KIKI_MODEL`, optional `KIKI_REVIEW_MODEL`, and `KIKI_KEY` if required. F11 opens session settings. Check the files selected for transmission before submitting.

### ke history shortcuts in the beta.5 release

Press F8 in an unmodified file. During review press F1 then F8, or Ctrl+J. F8 alone still compares changes during review.

- Use Left/Right to change blocks and Up/Down to scroll. Choose the explanation level with F3. Press F2 to write a question and F2 to send the before/after block and up to three recent exchanges.
- F6 requests a new proposal for one file. It sends the full file and up to three exchanges, plus the original request and candidate during review. Review and approve the new proposal before saving.
- F4 searches project history. Enter opens the selected result. F5 refreshes. F7 toggles plain-text storage. F9 deletes a saved conversation. Confirm changes with uppercase Y or cancel with Esc.

Back up your projects and settings before rollback. Older versions can discard client labels and the preferred explanation level when writing history.
