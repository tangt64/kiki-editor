# KIKI Editor Desktop 1.2.0-beta.5

[한국어](README.md) · English

Requires Windows x64 and the [Microsoft Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/#download-section). If necessary, install the runtime from Microsoft before running setup.

1. Verify the ZIP's SHA-256 against the release checksum and extract it into a new folder.
2. Run `.\setup.ps1 -Action Install` from that folder.
3. Open **KIKI Editor** from the Start menu and select a file or project folder.

Close the app and run `.\setup.ps1 -Action Update` from the newer package. Run `.\setup.ps1 -Action Rollback` to restore the previous executable or `.\setup.ps1 -Action Remove` to uninstall. Keep projects outside the install directory.

Set `KIKI_URL`, `KIKI_MODEL`, optional `KIKI_REVIEW_MODEL`, and any required key in your launching environment. Restart the app after changing settings. Check the file scope before asking the model to generate and review changes. Inspect the diff and explicitly approve the final selection to save it.

### Shared local history in the beta.5 release

Open the **same project folder** with the same user and settings directory in Web, Desktop and ke. Opening one file directly creates a separate workspace. Enable history to persist approved changes. Pending conversations stay in the review session.

In Web and Desktop, open **AI 이력** or press Ctrl+Shift+H. Refresh to see other clients’ replies. Each new answer identifies the client and explanation level. If another window updated the conversation first, refresh and ask again. To move between operating systems, export JSON under **보관 및 백업**, enable history in the destination project and import the backup there. Keep this plain-text file outside source control. An import never modifies source files or grants approval.

Back up your projects and settings before rollback. Older versions can discard client labels and the preferred explanation level when writing history.
