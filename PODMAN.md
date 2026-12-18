# KIKI Editor · Podman 배포

WEB 18 작업 트리의 Linux 공유 웹 서버용이다. 정식 배포 버전과 구분하기 위해 로컬 이미지 이름은 `localhost/kiki-editor:web18`로 정했다. 실행 파일의 버전 표시는 기존 1.0.0이다. 테스트한 환경은 Rocky Linux 9, amd64, rootless Podman 5다.

## 빌드와 실행

일반 사용자로 저장소 루트에서 실행한다. 빌드 시 Docker Hub, npm, Go 모듈 및 Alpine 패키지 저장소에 접근한다. Node와 Go는 빌드 단계에만 설치된다. Containerfile은 앱과 웹 번들을 소스에서 빌드한다. 관리 파일과 프로젝트는 이미지에 넣지 않는다.

~~~bash
bash podman.sh build
bash podman.sh init
bash podman.sh run
bash podman.sh check
~~~

최초 한 번 init에서 12바이트 이상의 암호를 입력한다. 기존 계정 설정은 덮어쓰지 않는다. [로그인 화면](http://127.0.0.1:8190/)에서 사용자와 프로젝트 모두 `demo`를 입력한다. 다른 PC에서는 `ssh -N -L 8190:127.0.0.1:8190 user@server`로 터널을 연 뒤 같은 주소로 접속할 수 있다.

컨테이너 내부는 10001:10001로 실행한다. keep-id로 이 사용자와 호스트의 실행 계정을 연결한다. 마운트에는 SELinux 전용 라벨을 적용하므로 전용 디렉터리를 사용한다. 시스템 폴더나 홈 전체를 연결하지 않는다.

| 환경변수 | 기본값 | 용도 |
|---|---|---|
| KIKI_IMAGE_NAME | localhost/kiki-editor:web18 | 빌드·실행·내보내기 이미지 |
| KIKI_NAME | kiki-editor | 컨테이너 이름 |
| KIKI_PORT | 8190 | 호스트 127.0.0.1의 포트 |
| KIKI_PUBLIC_ORIGIN | http://127.0.0.1:호스트포트 | 정확한 브라우저 주소. 경로와 마지막 슬래시 제외 |
| KIKI_DATA | $HOME/.local/share/kiki-editor | 호스트 영구 데이터의 절대 경로 |
| KIKI_MODEL_SECRET | 미설정 | KIKI_KEY로 전달할 Podman secret 이름 |

- `admin/team.accounts.json`은 계정·프로젝트 설정이다. 컨테이너에서는 읽기 전용이다. Root는 컨테이너 기준 `/projects/demo` 형식으로 지정한다. 계정 파일 변경 시 기존 세션이 만료된다.
- `private/`에 사용자 설정·검토 보관본·승인 기록을 보존한다. 보관본은 평문이다.
- `projects/demo/`에 편집 파일을 넣는다. 사용자마다 프로젝트 디렉터리를 분리한다. 공유 모드의 직접 열린 폴더에서는 셸, Git 작업, 빌드가 차단된다. 터미널랩의 실제 VM은 [별도 연결 설정](TERMINAL_LAB.md)이 필요하다.
- 실행 중 `podman logs kiki-editor`로 상태를 확인한다. `bash podman.sh stop`은 컨테이너를 정지·제거하고 호스트 파일을 유지한다. 변경한 환경이나 새 이미지를 적용하려면 stop 후 run한다. 부팅 시 자동 시작은 별도 서비스 설정이 필요하다.

## 이미지 이동과 업데이트

빌드 서버에서 `bash podman.sh save`를 실행한다. dist 아래 생성된 -bundle.tar.gz와 해당 .sha256을 VM의 빈 디렉터리로 전송한다. 번들에는 이미지와 내부 체크섬, 실행 스크립트, 테스트와 이 안내서가 포함된다. 파일명은 실제 이름으로 바꾼다.

~~~bash
sha256sum -c kiki-editor-IMAGE_ID-bundle.tar.gz.sha256
tar -xzf kiki-editor-IMAGE_ID-bundle.tar.gz
sha256sum -c kiki-editor-IMAGE_ID.tar.sha256
podman load -i kiki-editor-IMAGE_ID.tar
bash podman.sh init  # 첫 설치에만
bash podman.sh run
~~~

업데이트 전 데이터 디렉터리를 백업하고 기존 이미지에 별도 태그를 붙인다. 이전 이미지로 돌아가려면 stop 후 `KIKI_IMAGE_NAME=localhost/kiki-editor:previous bash podman.sh run`을 실행한다. 호스트 파일은 자동 복원되지 않는다.

## HTTPS 프록시

같은 VM의 TLS 프록시를 사용하는 경우 인증서와 DNS를 먼저 준비한다. 실행 전에 `export KIKI_PUBLIC_ORIGIN=https://editor.example.org`를 설정한다. 공유 웹에서 지정한 Host와 Origin을 검사하며 프록시가 임의의 Origin을 정상 값으로 바꾸면 안 된다. 컨테이너 내부 전용 KIKI_CONTAINER_ORIGIN은 스크립트가 설정한다. 일반 로컬 실행에서는 설정하지 않는다.

Nginx의 HTTPS 전용 server 블록에 아래 location을 적용한다. 호스트 포트를 바꿨다면 proxy_pass도 맞춘다. 초기 테스트는 접근 대상을 제한하고 로그인 요청 빈도 제한을 적용한다.

~~~nginx
location / {
    proxy_pass http://127.0.0.1:8190;
    proxy_http_version 1.1;
    proxy_set_header Host $http_host;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_buffering off;
    proxy_read_timeout 3600s;
    client_max_body_size 8m;
}
~~~

## 모델 연결

기본 demo 권한에는 외부 모델 전송이 없다. 허용할 프로젝트의 Allow에 `send_to_model`을 추가한다. 데이터 폴더의 model.env에는 KIKI_URL, KIKI_MODEL, KIKI_REVIEW_MODEL을 한 줄씩 KEY=value 형식으로 지정한다. URL은 컨테이너에서 도달 가능한 주소여야 한다. 인증 키는 파일이나 빌드 인수에 넣지 않는다.

~~~bash
read -rs -p '모델 키: ' key
printf '%s' "$key" | podman secret create kiki-api -
unset key
export KIKI_MODEL_SECRET=kiki-api
bash podman.sh run
~~~

## 검증

빌드 후 `python3 podman_test.py`를 실행하면 임시 데이터와 임의의 로컬 포트에서 로그인, 잘못된 Origin 거부, 승인 이전 원본 유지, 승인 후 저장, 컨테이너 재생성 후 파일 및 승인 기록 유지를 검사한다. HTTPS 주소는 요청 헤더로 모의 검증한다. 실제 TLS 인증서와 외부 VM 연결은 배포 환경에서 확인한다.
