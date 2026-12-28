# KIKI Editor Web 1.0.1

한국어 · [English](README.en.md)

브라우저에서 파일을 편집하고 모델이 제안한 변경을 검토하는 Go 기반 에디터입니다. 변경 블록을 확인한 뒤 승인하면 작업 파일에 저장됩니다. 개발 도구는 신뢰하는 프로젝트에서 선택해 사용합니다.

## Windows x64

1. ZIP을 새 폴더에 풀고 해당 파일의 SHA-256을 릴리스 체크섬 목록과 비교합니다.
2. 압축을 푼 폴더에서 `.\setup.ps1 -Web -Action Install`을 실행합니다.
3. 설치를 마치면 표시된 실행 파일을 `-gui PROJECT`로 실행하고 터미널에 출력된 세션 주소를 엽니다.

이미 설치되어 있으면 같은 스크립트에 `-Action Update`를 사용합니다. 직전 실행 파일로 복구하려면 설치 프로그램의 `-Action Rollback`을 사용합니다.

## Linux amd64

```sh
sha256sum -c --ignore-missing KIKI-Editor-Web-1.0.1-SHA256SUMS.txt
mkdir -p kiki-1.0.1
tar -xzf KIKI-Editor-Web-1.0.1-linux-amd64.tar.gz -C kiki-1.0.1
./kiki-1.0.1/kiki -gui ./kiki-1.0.1/example.txt
```

업데이트는 새 버전 폴더에 풀어 실행 경로를 변경합니다. 이전 폴더로 돌아가면 실행 파일을 롤백할 수 있습니다. 프로젝트와 사용자 설정은 버전 폴더 밖에 보관하세요.

## 모델 연결

선택한 OpenAI 호환 Chat Completions API를 `KIKI_URL`과 `KIKI_MODEL`로 지정합니다. 필요한 키는 `KIKI_KEY` 환경 변수로 전달합니다. 모델에 전송할 파일 목록과 원본·후보 비교를 확인하세요. 로컬 앱에 모델과 계정은 직접 설정합니다.
