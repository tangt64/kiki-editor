# KIKI Editor · ke 1.1.0

[한국어](README.md) · English

Standalone terminal editor for Linux amd64. The installer needs a Linux shell, `flock`, and `sha256sum`.

~~~sh
sha256sum -c KIKI-Editor-ke-1.1.0-SHA256SUMS.txt
mkdir -p ke-1.1.0
tar -xzf KIKI-Editor-ke-1.1.0-linux-amd64.tar.gz -C ke-1.1.0
cd ke-1.1.0
sh install-ke.sh install ./ke
"$HOME/.local/bin/ke" ./example.txt
~~~

Extract the next version into a separate directory and use `sh install-ke.sh update ./ke`. Use `sh install-ke.sh rollback` to restore the previous executable. Keep projects outside the extracted directory. To choose an install directory, pass it as the final argument. For rollback with a custom directory, pass an empty string as the binary argument.

Use F1 for help, F7 for AI, and F10 to exit. Use F2 to submit the prompt or review criteria. Include changes, press F12 for final review, and press F2 to approve and save. Configure your own OpenAI-compatible endpoint using `KIKI_URL`, `KIKI_MODEL`, optional `KIKI_REVIEW_MODEL`, and `KIKI_KEY` if required. F11 opens session settings. Check the files selected for transmission before submitting.
