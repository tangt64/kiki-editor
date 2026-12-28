# KIKI Editor 데스크톱 베타 1.2.0-beta.2

한국어 · [English](README.en.md)

Ubuntu 24.04 x64에서 GTK 3와 WebKitGTK 4.1을 사용합니다. 기존 X11 또는 Wayland 데스크톱 세션에서 실행하세요. 한글 입력은 데스크톱과 연동된 IBus 한글 입력기를 사용할 수 있습니다.

~~~sh
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0
sha256sum -c KIKI-Editor-Desktop-1.2.0-beta.2-SHA256SUMS.txt
mkdir -p kiki-desktop-beta
tar -xzf KIKI-Editor-Desktop-1.2.0-beta.2-linux-amd64.tar.gz -C kiki-desktop-beta
cd kiki-desktop-beta
./install-desktop-linux.sh install
"$HOME/.local/bin/kiki-desktop" -desktop "$PWD/example.txt"
~~~

새 패키지에서 `./install-desktop-linux.sh update`를 실행합니다. 직전 버전 복원은 `./install-desktop-linux.sh rollback`을 사용합니다. 같은 설치 경로에서 **KIKI Editor (Beta)** 실행 항목도 사용할 수 있습니다.
