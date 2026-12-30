# KIKI Editor Desktop Beta 1.2.0-beta.5

[한국어](README.md) · English

This beta targets Ubuntu 24.04 x64 and requires GTK 3 and WebKitGTK 4.1. Launch it from an X11 or Wayland desktop session. For Korean input, configure the IBus Hangul engine in your desktop session.

~~~sh
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0
sha256sum -c --ignore-missing KIKI-Editor-Desktop-1.2.0-beta.5-SHA256SUMS.txt
mkdir -p kiki-desktop-beta
tar -xzf KIKI-Editor-Desktop-1.2.0-beta.5-linux-amd64.tar.gz -C kiki-desktop-beta
cd kiki-desktop-beta
./install-desktop-linux.sh install
"$HOME/.local/bin/kiki-desktop" -desktop "$PWD/example.txt"
~~~

Run `./install-desktop-linux.sh update` from the newer package. Use `./install-desktop-linux.sh rollback` to restore the previous release. The installer adds a **KIKI Editor (Beta)** desktop entry.

### Shared local history in the beta.5 release

Open the **same project folder** with the same user and settings directory in Web, Desktop and ke. Opening one file directly creates a separate workspace. Enable history to persist approved changes. Pending conversations stay in the review session.

In Web and Desktop, open **AI 이력** or press Ctrl+Shift+H. Refresh to see other clients’ replies. Each new answer identifies the client and explanation level. If another window updated the conversation first, refresh and ask again. To move between operating systems, export JSON under **보관 및 백업**, enable history in the destination project and import the backup there. Keep this plain-text file outside source control. An import never modifies source files or grants approval.

Back up your projects and settings before rollback. Older versions can discard client labels and the preferred explanation level when writing history.
