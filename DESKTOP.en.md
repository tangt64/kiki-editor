# KIKI Editor Desktop 1.2.0-beta.1

[한국어](README.md) · English

Requires Windows x64 and the [Microsoft Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/#download-section). If necessary, install the runtime from Microsoft before running setup.

1. Verify the ZIP's SHA-256 against the release checksum and extract it into a new folder.
2. Run `.\setup.ps1 -Action Install` from that folder.
3. Open **KIKI Editor** from the Start menu and select a file or project folder.

Close the app and run `.\setup.ps1 -Action Update` from the newer package. Run `.\setup.ps1 -Action Rollback` to restore the previous executable or `.\setup.ps1 -Action Remove` to uninstall. Keep projects outside the install directory.

Set `KIKI_URL`, `KIKI_MODEL`, optional `KIKI_REVIEW_MODEL`, and any required key in your launching environment. Restart the app after changing settings. Check the file scope before asking the model to generate and review changes. Inspect the diff and explicitly approve the final selection to save it.
