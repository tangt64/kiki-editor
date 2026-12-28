# KIKI Editor Desktop Beta 1.2.0-beta.2

[한국어](README.md) · English

This beta targets Ubuntu 24.04 x64 and requires GTK 3 and WebKitGTK 4.1. Launch it from an X11 or Wayland desktop session. For Korean input, configure the IBus Hangul engine in your desktop session.

~~~sh
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0
sha256sum -c KIKI-Editor-Desktop-1.2.0-beta.2-SHA256SUMS.txt
mkdir -p kiki-desktop-beta
tar -xzf KIKI-Editor-Desktop-1.2.0-beta.2-linux-amd64.tar.gz -C kiki-desktop-beta
cd kiki-desktop-beta
./install-desktop-linux.sh install
"$HOME/.local/bin/kiki-desktop" -desktop "$PWD/example.txt"
~~~

Run `./install-desktop-linux.sh update` from the newer package. Use `./install-desktop-linux.sh rollback` to restore the previous release. The installer adds a **KIKI Editor (Beta)** desktop entry.
