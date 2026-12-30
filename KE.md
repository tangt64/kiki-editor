# KIKI Editor · ke 1.2.0-beta.5

한국어 · [English](README.en.md)

Linux amd64에서 Go, Node.js, 브라우저 없이 실행하는 터미널 에디터입니다. 설치 스크립트는 Linux의 `sh`, `flock`, `sha256sum`을 사용합니다.

~~~sh
sha256sum -c KIKI-Editor-ke-1.2.0-beta.5-SHA256SUMS.txt
mkdir -p ke-1.2.0-beta.5
tar -xzf KIKI-Editor-ke-1.2.0-beta.5-linux-amd64.tar.gz -C ke-1.2.0-beta.5
cd ke-1.2.0-beta.5
sh install-ke.sh install ./ke
"$HOME/.local/bin/ke" ./example.txt
~~~

최신 압축을 별도 폴더에 푼 뒤 `sh install-ke.sh update ./ke`로 갱신하고, 직전 실행 파일은 `sh install-ke.sh rollback`으로 복원합니다. 프로젝트는 패키지 폴더 밖에 보관하세요. 설치 경로를 바꾸려면 마지막 인자로 지정합니다. 롤백에서 경로를 지정할 때는 바이너리 인자로 빈 문자열을 전달합니다.

F1은 도움말, F7은 AI 요청, F10은 종료입니다. AI 요청과 검토 입력은 F2로 전송합니다. 변경을 포함한 뒤 F12로 최종 내용을 확인하고 F2로 승인 저장합니다. 모델은 `KIKI_URL`, `KIKI_MODEL`, 선택적 `KIKI_REVIEW_MODEL`, 필요한 경우 `KIKI_KEY`를 직접 설정합니다. F11에서 세션 모델을 확인할 수 있습니다. 전송할 파일을 확인한 후 요청하세요.

### ke 문답 단축키 (v1.2.0-beta.5 공개 베타)

수정하지 않은 파일에서 F8을 누른다. 검토 중에는 F1을 누른 뒤 F8을 누르거나 Ctrl+J를 쓴다. 기존 비교 화면은 검토 중 F8로 연다.

- ←/→로 블록을 고르고 ↑/↓로 이력을 읽는다. F3으로 설명 수준을 고른 뒤 F2로 질문을 작성하고 F2로 보낸다. 변경 전후 블록과 최근 문답 최대 3개가 전송된다.
- F6은 문답을 반영해 단일 파일의 새 변경을 제안한다. 전체 파일이 전송되며 검토 중이면 최초 요청과 후보도 포함된다. 새 제안은 다시 검토하고 승인해야 저장된다.
- F4로 프로젝트 이력을 검색하고 Enter로 이동한다. F5로 새로고침한다. F7로 평문 저장을 켜거나 끄고 F9로 저장된 블록의 문답을 삭제한다. 변경은 대문자 Y로 확인한다. Esc로 돌아간다.

롤백 전에 프로젝트와 설정 폴더를 백업하세요. 이전 버전에서 이력을 저장하면 문답 출처와 설명 수준 설정이 사라질 수 있습니다.
