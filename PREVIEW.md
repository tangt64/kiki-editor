# WEB 41 · 초대 전용 베타 배포

대상 도메인은 `editor.dustbox.kr`입니다. 이 패키지는 로컬 리허설을 위한 개발본입니다. 기존 Web 1.0.0 정식 배포본과 별도로 관리합니다.

## 준비

배포 파일명에 `editor.dustbox.kr`이 포함된 묶음을 사용하세요. 기존 설치에서 전환할 때는 데이터 경로와 컨테이너 이름을 유지하고, 이전 백엔드를 중지한 뒤 새 스크립트로 다시 생성하세요. 인증서와 Nginx 설정도 함께 바꾸고 새 주소로 다시 로그인하세요. 기존 브라우저의 임시 작업은 전환 전에 저장하세요.

전용 Linux VM의 일반 사용자 계정에 rootless Podman과 메모리·프로세스 제한을 지원하는 cgroup v2를 준비합니다. Nginx는 같은 VM에서 실행합니다. 외부에는 HTTPS만 열고 백엔드 8191은 루프백에 둡니다. 기존 서비스나 설정 파일을 교체하기 전에 운영자가 대상과 복원 지점을 확인합니다.

소스에서 빌드하려면 저장소 루트에서 `bash preview.sh build`를 실행합니다. 개발본을 옮길 때는 `bash preview.sh save`로 만든 압축 파일과 외부 체크섬을 전달합니다. 수신 측에서 체크섬을 확인하고 빈 폴더에 압축을 푼 다음 내부 tar 체크섬도 확인합니다. `podman load -i 이미지파일.tar` 출력에 나타난 태그를 사용합니다. 리허설 이미지 태그는 `localhost/kiki-editor:preview-qa`입니다.

~~~bash
export KIKI_IMAGE_NAME=localhost/kiki-editor:preview-qa
export KIKI_DATA="$HOME/.local/share/kiki-preview"
bash preview.sh admin add tester 7
bash preview.sh admin list
bash preview.sh run
bash preview.sh check
~~~

암호는 터미널에서 입력합니다. 기본 프로젝트는 demo입니다. 관리 명령은 `admin disable tester`, `admin enable tester`, `admin renew tester 7`, `admin password tester`입니다. 계정 변경은 기존 세션 전체를 만료시킵니다. 계정과 개인 작업공간은 `$KIKI_DATA/admin`에, 보관함·승인 로그는 `$KIKI_DATA/private`에 남습니다. 운영 중 두 경로를 외부에 제공하지 마세요. 전체 데이터 폴더와 이미지 ID를 함께 백업합니다.

웹 컨테이너에서는 모델 키·호스트 컨테이너 소켓을 전달하지 않습니다. Playground의 서버 실행과 터미널, 모델 호출은 비활성화됩니다. 로컬 WEB 39 실행 환경은 별도로 유지합니다. WSL에서 사용자 systemd 예약이 불가능하면 테스트에 한해 `export KIKI_MANUAL_HEALTH=1`을 설정하고 `bash preview.sh check`로 검사합니다. 이 경우 예약된 컨테이너 상태 검사는 없습니다.

## HTTPS와 공개 전 확인

1. 대상 IP와 DNS 관리 권한을 확인합니다. DNS 인증으로 도메인 인증서를 발급하고 갱신 절차를 정합니다. 인증서와 개인 키는 배포 묶음에 넣지 않습니다.
2. `preview.nginx.conf`의 인증서 경로와 포트를 확인해 Nginx http 블록에서 포함합니다. 설정에는 로그인 요청 제한, 허용 경로와 본문 크기 제한이 있습니다. 기존 서버와 충돌 여부를 확인하고 `nginx -t` 통과 후 적용합니다. 처음에는 테스트 담당자의 주소만 접근시키세요.
3. 내부 테스트에서 `curl --resolve editor.dustbox.kr:443:대상IP https://editor.dustbox.kr/`로 인증서와 응답을 확인합니다. 관리자 계정 발급, 승인 저장, 로그아웃, 세션 회수, 재시작, 데이터 복원까지 검증합니다.
4. 공개가 승인되면 DNS에 대상 IP를 연결합니다. 접근 범위를 점진적으로 넓히며 429와 5xx 응답, 지연, 메모리, 디스크 사용량을 관찰합니다. 이번 로컬 검사는 운영 수용량의 근거로 사용하지 않습니다.

## 반복 검증과 복원

`python3 preview_test.py`는 OpenSSL, Python 3.9 이상, 로컬의 `docker.io/library/nginx:1.29-alpine` 이미지와 위 편집기 이미지를 사용합니다. 임시 인증서의 호스트 이름과 신뢰를 확인하고, 실제 도메인에 접속하지 않습니다. 사용 중인 서버와 별도의 임시 폴더·포트·계정을 사용하며 종료 시 테스트 컨테이너와 데이터를 정리합니다.

중단할 때는 먼저 프록시 접근을 닫고 `bash preview.sh stop`을 실행합니다. 배포 직전 백업과 현재 데이터를 각각 보존합니다. 이전 이미지와 호환되는 데이터 사본으로 `KIKI_DATA`와 `KIKI_IMAGE_NAME`을 지정하고 다시 시작합니다. 검증 후 프록시와 DNS를 복구합니다.
