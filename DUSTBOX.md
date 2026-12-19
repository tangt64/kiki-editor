# editor.dustbox.kr · 데모용 KIKI Editor

초대 계정과 임시 계정으로 예제를 체험하는 데모용 환경이다. 승인한 파일은 서버에 저장되므로 민감한 정보나 비공개 코드를 입력하지 않도록 안내한다.

기존 Dustbox 호스트에서 rootless Podman과 사용자 systemd를 사용한다. 기존 Nginx의 8080 포트에 독립 가상 호스트를 추가했다. 인터넷에서 이 포트를 직접 열지 않는다.

| 구성 | 위치 및 설정 |
|---|---|
| 배포 경로 | `~/.local/lib/kiki-dustbox`에서 현재 릴리스로 연결 |
| 서비스 | `kiki-dustbox.service` |
| 가상 호스트 | dustbox-kr-frontend의 `/etc/nginx/conf.d/zz-kiki-editor.conf` |
| 중계 | 기존 Nginx 네트워크의 루프백 3191 → 전용 Unix 소켓 |
| 에디터 | 네트워크 없음, 읽기 전용 이미지, CPU 3번 한 개에 고정, 메모리 1 GiB, PID 128개 |
| 저장소 | `~/.local/share/kiki-dustbox` |
| 운영 상태 | 외부 HTTPS 로그인·승인 저장·재로그인 확인. WEB 43 임시 발급 활성화, WEB 44 관리자 세션 종료 및 계정 만료 확인 |

## 계정과 파일 저장 위치

### 선택 기능 · 임시 계정 발급

기본값은 초대 전용이다. 이 기능을 포함한 이미지와 dustbox.sh를 함께 배포한 후 공개 데모를 운영할 때만 서비스 환경 파일 `~/.config/kiki-dustbox.env`에 `KIKI_TRIALS=1`을 설정하고 `systemctl --user restart kiki-dustbox.service`를 실행한다. 끄려면 값을 0으로 바꾸고 재시작한다. 활성화하면 로그인 화면을 열 수 있는 누구나 계정을 발급받을 수 있다.

발급은 기존 POST /login 경로를 사용한다. 서버당 발급 간격은 10초, 동시 유효 계정은 최대 8개, 계정당 세션은 최대 2개다. 유효 기간은 발급 시점부터 1시간이다. 파일과 개인 설정은 64 MiB tmpfs의 계정별 폴더에 보관하고 계정당 최대 4 MiB를 허용한다. 만료 후 세션이 종료되면 폴더를 정리한다. 컨테이너 교체 시 임시 공간은 소멸한다. 계정은 메모리에서만 관리하므로 초대 계정 목록에는 표시되지 않는다.

컨테이너 없이 테스트할 때는 기존 베타 서버에만 `KIKI_TRIAL_DIR`을 설정한다. 프로젝트 외부에 만든 전용 쓰기 가능 임시 폴더의 절대 경로를 사용한다. 일반 디스크에서는 서버 강제 종료 시 임시 폴더가 남을 수 있다.

### WEB 44 · 데모 관리자

임시 계정 기능이 활성화된 환경에서 [데모 관리자](https://editor.dustbox.kr/#admin)를 연다. 서비스 소유자가 서버의 비공개 터미널에서 다음 명령으로 15분짜리 관리 키를 발급한다.

~~~bash
cd ~/.local/lib/kiki-dustbox
bash dustbox.sh admin-key
~~~

출력된 키를 관리자 화면에 입력한다. 키를 채팅, 로그, URL에 남기지 않는다. 새 키를 발급하면 기존 키는 즉시 무효화된다. 서버의 읽기 전용 계정 마운트에는 키의 해시와 만료 시각만 저장한다. 브라우저의 **나가기**는 현재 화면의 키만 지운다. 모든 접속에서 키를 회수하려면 같은 폴더에서 `bash dustbox.sh revoke-key`를 실행한다.

**새로고침**으로 현황을 갱신한다. 임시 발급 일시 중지는 현재 계정에 영향을 주지 않으며 재시작 시 초기화된다. 세션 종료는 선택한 사용자를 로그아웃하고 파일을 보존한다. 임시 계정 만료는 접근을 회수하고 파일을 정리하므로 복구할 수 없다. 최근 관리 작업 20개는 메모리에만 남는다. 초대 계정은 상태·만료일·세션 확인과 세션 종료를 지원한다.

### 초대 계정 관리

초대 계정 발급과 권한 변경은 운영 서버에서 서비스 소유자가 아래 명령으로 수행한다. 암호는 프롬프트에 입력한다. 계정 파일을 변경하면 기존 공유 세션이 모두 만료된다.

~~~bash
cd ~/.local/lib/kiki-dustbox
bash dustbox.sh admin add myeditor 7
bash dustbox.sh admin list
bash dustbox.sh check
systemctl --user status kiki-dustbox.service
~~~

프로젝트는 `demo`다. 기본 만료는 7일이며 1~90일 사이로 설정할 수 있다. `admin renew myeditor 14`, `admin disable myeditor`, `admin enable myeditor`, `admin password myeditor`로 관리한다. 계정 파일 변경 시 기존 세션이 만료된다. 계정 정지나 만료 후에도 파일은 유지된다. 배포 검사 계정은 비활성화했다.

- `admin/team.accounts.json`에 계정과 작업공간 배정 정보를 저장한다. 컨테이너에서 보는 절대 경로는 `/admin/workspaces/<ID>`다.
- `admin/workspaces/<ID>`에 사용자 승인 후 원본을 저장한다. `private/<사용자 해시>`에는 설정, 검토 기록, 승인 로그와 Studio 설계를 보관한다. 장기 설계 파일은 평문 JSON이다.
- 개인별 기본 한도는 64 MiB다. 프로젝트와 개인 폴더의 일반 파일 크기를 더해 앱의 승인 저장과 설계·설정·검토 저장 시 검사한다. 승인 로그 여유로 8 KiB를 확보한다. 임시 파일, 파일시스템 블록과 외부 쓰기를 강제 제한하는 운영체제 디스크 쿼터는 아니다. 프로젝트명 옆 사용량은 마지막 상태 조회 기준이다.
- `~/.config/kiki-dustbox.env`에 `KIKI_BETA_STORAGE_MIB=128`처럼 전체 계정의 기본 한도(1~1024)를 정한다. `KIKI_DATA`를 바꿀 때는 절대 경로를 쓰고 서비스를 중지한 뒤 전체 데이터와 권한을 보존해 복사한다. 별도 CLI로 관리할 때도 같은 환경변수를 내보낸다. 변경 후 서비스를 다시 시작한다.
- 백업에는 admin과 private을 포함하고 socket은 제외한다. 사용자 홈과 Dustbox 본체 DB, Podman 소켓은 에디터에 연결하지 않는다. 전용 컨테이너는 기존 서비스와 같은 호스트 계정을 사용한다. 서버 실행, 모델 호출, 터미널은 비활성화 상태다.

## 공개 전 확인

2026-12-18에 HAProxy의 fe_http에서 editor.dustbox.kr을 HTTPS로 301 전환하고 fe_https에서 해당 Host를 유지해 be_dustbox_front로 전달하도록 적용했다. 변경 전 설정은 서버의 /root/haproxy.cfg.before-editor-20261218155816에 있다. DNS 대상과 TLS 종단은 운영 환경에서 확인한다. 기존 사이트의 공개 프록시 IP를 DNS 원본에 복사하지 않는다. HTTPS 인증서와 리디렉션, 상위 도메인 쿠키 범위, 로그인 요청 제한을 확인한 뒤 초대한다. 중계 전 쿠키와 Authorization 헤더를 지우며 에디터는 자체 세션을 사용한다.

~~~bash
curl -fsS -H 'Host: editor.dustbox.kr' http://127.0.0.1:8080/ | grep data-beta
curl -fsS -H 'Host: www.dustbox.kr' http://127.0.0.1:8080/ >/dev/null
~~~

## 재배포·롤백

1. 계정 데이터를 백업한다. 새 릴리스는 별도 폴더에 풀고 SHA-256 검증 후 이미지 아카이브를 `podman load -i dustbox-image.tar`로 불러온다. 이전 이미지 ID와 서비스 파일을 보존한다. 배포 파일에는 실제 계정과 인증서가 없다.
2. `systemctl --user stop kiki-dustbox.service` 후 새 릴리스로 심볼릭 링크를 바꾸고 서비스 파일 변경 시 사용자 systemd를 다시 읽는다. `systemctl --user start kiki-dustbox.service` 후 `bash dustbox.sh check`로 확인한다. CPU 번호는 대상 호스트에서 유효해야 한다. 중계에 사용하는 기존 Nginx 이미지, setfacl, SELinux와 네트워크 경로를 확인한다.
3. 기존 프런트 컨테이너를 재생성하면 추가 설정 파일이 사라질 수 있다. `dustbox.nginx.conf`를 위 가상 호스트 경로에 다시 넣고 컨테이너 안에서 `nginx -t` 후 `nginx -s reload`한다. 기존 기본 설정은 유지한다. Pod 네트워크가 재생성되면 에디터 서비스도 재시작한다.
4. 철회 시 추가 가상 호스트 파일만 제거하고 설정 검사와 다시 읽기를 수행한다. `systemctl --user disable --now kiki-dustbox.service`로 중지한다. 사용자 데이터는 삭제하지 않는다. 기존 www 응답을 재확인한다.
