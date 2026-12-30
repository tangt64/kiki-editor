# KIKI Editor 데스크톱 베타 1.2.0-beta.5

한국어 · [English](README.en.md)

Ubuntu 24.04 x64에서 GTK 3와 WebKitGTK 4.1을 사용합니다. 기존 X11 또는 Wayland 데스크톱 세션에서 실행하세요. 한글 입력은 데스크톱과 연동된 IBus 한글 입력기를 사용할 수 있습니다.

~~~sh
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0
sha256sum -c --ignore-missing KIKI-Editor-Desktop-1.2.0-beta.5-SHA256SUMS.txt
mkdir -p kiki-desktop-beta
tar -xzf KIKI-Editor-Desktop-1.2.0-beta.5-linux-amd64.tar.gz -C kiki-desktop-beta
cd kiki-desktop-beta
./install-desktop-linux.sh install
"$HOME/.local/bin/kiki-desktop" -desktop "$PWD/example.txt"
~~~

새 패키지에서 `./install-desktop-linux.sh update`를 실행합니다. 직전 버전 복원은 `./install-desktop-linux.sh rollback`을 사용합니다. 같은 설치 경로에서 **KIKI Editor (Beta)** 실행 항목도 사용할 수 있습니다.

### 로컬 AI 코드 이력 공유 (v1.2.0-beta.5 공개 베타)

같은 사용자와 설정 폴더에서 **같은 프로젝트 폴더**를 열면 WEB·데스크톱·ke가 승인된 변경과 문답을 공유한다. 파일 하나만 직접 연 경우는 별도 작업공간이다. 이력 저장은 기본적으로 꺼져 있고, 켜면 코드와 문답이 설정 폴더에 평문으로 저장된다. 승인 전 문답은 해당 검토 세션에서만 유지된다.

WEB·데스크톱에서 **AI 이력** 또는 Ctrl+Shift+H로 열고 새로고침 버튼으로 다른 창의 문답을 확인한다. 각 질문에는 작성한 화면과 설명 수준이 표시된다. 같은 문답이 먼저 변경되면 이력을 갱신하고 다시 질문한다. 다른 운영체제로 옮길 때는 **보관 및 백업**에서 JSON을 내보내고 대상 프로젝트에서 저장을 켠 뒤 가져온다. 백업은 소스 저장소 밖에 보관한다. 가져오기는 원본 코드와 승인 상태를 바꾸지 않는다.

롤백 전에 프로젝트와 설정 폴더를 백업하세요. 이전 버전에서 이력을 저장하면 문답 출처와 설명 수준 설정이 사라질 수 있습니다.
