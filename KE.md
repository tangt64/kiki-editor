# KIKI Editor · ke 1.1.0

한국어 · [English](README.en.md)

Linux amd64에서 Go, Node.js, 브라우저 없이 실행하는 터미널 에디터입니다. 설치 스크립트는 Linux의 `sh`, `flock`, `sha256sum`을 사용합니다.

~~~sh
sha256sum -c KIKI-Editor-ke-1.1.0-SHA256SUMS.txt
mkdir -p ke-1.1.0
tar -xzf KIKI-Editor-ke-1.1.0-linux-amd64.tar.gz -C ke-1.1.0
cd ke-1.1.0
sh install-ke.sh install ./ke
"$HOME/.local/bin/ke" ./example.txt
~~~

최신 압축을 별도 폴더에 푼 뒤 `sh install-ke.sh update ./ke`로 갱신하고, 직전 실행 파일은 `sh install-ke.sh rollback`으로 복원합니다. 프로젝트는 패키지 폴더 밖에 보관하세요. 설치 경로를 바꾸려면 마지막 인자로 지정합니다. 롤백에서 경로를 지정할 때는 바이너리 인자로 빈 문자열을 전달합니다.

F1은 도움말, F7은 AI 요청, F10은 종료입니다. AI 요청과 검토 입력은 F2로 전송합니다. 변경을 포함한 뒤 F12로 최종 내용을 확인하고 F2로 승인 저장합니다. 모델은 `KIKI_URL`, `KIKI_MODEL`, 선택적 `KIKI_REVIEW_MODEL`, 필요한 경우 `KIKI_KEY`를 직접 설정합니다. F11에서 세션 모델을 확인할 수 있습니다. 전송할 파일을 확인한 후 요청하세요.
