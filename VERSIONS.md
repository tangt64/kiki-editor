# KIKI Editor 버전 관리

두 저장소의 기본 브랜치는 `main`이다. 최신 안정 소스는 `main`에서 받고, 특정 배포본을 재현하려면 해당 버전 태그를 사용한다. 문서나 배포 이력만 갱신한 경우 `main`이 최신 태그보다 앞설 수 있다.

| 원격 이름 | 저장소 | 역할 |
|---|---|---|
| `origin` | [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-editor) | 로컬 main의 기본 추적 대상 |
| `github` | [GitHub](https://github.com/tangt64/kiki-editor) | 동일한 안정 소스와 배포 태그 유지 |

## 내부 베타 반입 이력

2026-12-18 · WEB 43~44 데모 개발본. 배포 후 소스와 검증 기록을 114b92d1b9907c7945ef761b6bed955e80868c39에 커밋했다. Gitea와 GitHub의 기본 브랜치 main과 해당 커밋 일치를 확인했다. 표시 버전 1.0.0과 기존 v1.0.0 태그를 유지했다. 이미지 96e7fdfe848c, 릴리스 ~/dustbox-releases/kiki-716395bb53df, 실행 파일 SHA-256 716395bb53df4feb577fede08d4704ddd9130ebebf4e82de2092a558cefe41d2. 임시 발급과 데모 관리자 활성화, 외부 Edge 로그인·파일·관리 권한·만료 검증 완료. 복구 시 서비스 정지 후 localhost/kiki-editor:rollback-88ad5d4ad0d1을 localhost/kiki-editor:dustbox로 다시 태그하고 kiki-7cbf268 링크로 전환한다. KIKI_TRIALS 설정을 해제한 후 기동한다. 재시작 시 임시 계정과 임시 파일이 소멸한다.

2026-12-18 · WEB 42 데모 배포 커밋 7cbf268a2b29d9e4a27eb409db99e339058e2787. Gitea와 GitHub에서 기본 브랜치 main, 배포 시점 main 커밋, 기존 v1.0.0 태그 객체와 대상 일치를 대조했다. 표기 버전 1.0.0 유지, 정식 태그 추가 없음. Linux amd64 빌드의 미커밋 변경 없음과 실행 중 SHA-256 a24d8cac55b6f68a823e7da09006edaf70369ac467398d97019376a2b3b898bf를 확인했다. 이미지 88ad5d4ad0d1, 릴리스 ~/dustbox-releases/kiki-7cbf268. 복구 대상은 localhost/kiki-editor:rollback-dfb37d71c31a 및 kiki-5de83358d5f6 링크다. OCI 이미지 내장 HEALTHCHECK는 지원되지 않아 기존 systemd 감독 스크립트가 주기적으로 상태를 확인한다. Go 검사, 리뷰·저장소·베타 브라우저 테스트, 외부 승인 저장 및 재로그인 다운로드 검증 통과.

2026-12-18 · WEB 42 승인 후 중복 취소 409 수정 데모. c815df28d054 이후 미커밋 개발본, 표시 버전 1.0.0 유지. 정식 태그와 원격 동기화 없음. 이미지 dfb37d71c31a, 실행 파일 SHA-256 5de83358d5f6f9dd4794e9abf8beb0e8577073b985d8377191d6fbad57a1ab71, 릴리스 ~/dustbox-releases/kiki-5de83358d5f6. 복구 대상은 localhost/kiki-editor:rollback-ec8e09ab3980과 kiki-411be26143e6 링크다. Edge storage·beta 및 외부 취소·승인·다운로드 검증 통과.

2026-12-18 · editor.dustbox.kr 데모 전용 업데이트. c815df28d054 이후 미커밋 개발본으로 WEB 42와 데모용 안내를 반영했다. 표기 버전 1.0.0 유지, 정식 태그 발행 및 원격 동기화 없음. 기존 런타임에 Linux amd64 실행 파일을 교체했다. 이미지 ec8e09ab3980, 실행 파일 SHA-256 411be26143e6264a9a2f88cd896ce8361a0239390591f10940bae1ba1950d536, 릴리스 ~/dustbox-releases/kiki-411be26143e6. 복구 시 서비스 중지 후 localhost/kiki-editor:rollback-7a431f178632를 localhost/kiki-editor:dustbox로 다시 태그하고 이전 kiki-7a431f178632 링크로 전환한 뒤 기동한다. 외부 승인 업로드 및 재로그인 다운로드 일치 확인. 저장 후 부가 요청 409는 PROGRESS.md 참조.

2026-12-18 · Dustbox 내부 베타 개발본. 기준 커밋 `c815df28d054` 이후 미커밋 변경을 포함한다. 정식 버전·태그 발행과 양쪽 원격 동기화는 하지 않았다. 실행 파일의 기존 버전 표시는 1.0.0이며 배포본은 이미지 ID `7a431f178632`로 식별한다. 저장 한도, 네트워크 격리, Nginx 연동 및 운영 로그인·승인 저장·권한 회수를 확인했다. 외부 공개는 대기 중이다.

- `kiki-dustbox-7a431f178632.tar.gz` SHA-256 `29ac8f73a369d165be3820b37220b828f81a125ea23b24455f374f1bdd18623b`

## 정식 배포 이력

| 버전 | 배포 커밋 | 주요 변경 | 검증 및 동기화 |
|---|---|---|---|
| v1.0.0 | `c815df28d0548248499799a7a4bc6ba4d7fabe7a` | 웹 편집기, LLM 생성·검토·승인, Git·SSH, 공유 계정, 터미널랩 연동 | Windows·Linux amd64 배포 검증. [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-editor/src/tag/v1.0.0)와 [GitHub](https://github.com/tangt64/kiki-editor/tree/v1.0.0) 태그 일치 |

v1.0.0의 터미널랩과 모델은 모의 환경에서 검증했다. 실제 운영 포털, 배정 VM, 외부 유료 모델은 검증 범위에서 제외했다. 상세 결과는 [PROGRESS.md](PROGRESS.md), 설치와 롤백은 [README.md](README.md)를 참고한다.

새 배포를 완료하면 위 표의 맨 위에 한 행을 추가한다. 태그 생성 후 확정된 커밋 ID와 양쪽 검증 결과는 후속 문서 커밋에 기록한다. 이력을 갱신하기 위해 태그를 옮기지 않는다.

## 버전 번호

실행 파일에는 `MAJOR.MINOR.PATCH`, Git 태그에는 앞에 `v`를 붙인다. 아래 번호는 v1.0.0을 기준으로 한 예시다.

| 변경 범위 | 다음 버전 예시 |
|---|---|
| 기존 호환성을 유지하는 오류 수정 | `v1.0.1` |
| 기존 호환성을 유지하는 기능 추가 | `v1.1.0` |
| 기존 설정·API·사용 방식과 호환되지 않는 변경 | `v2.0.0` |

WEB 10~14는 개발 단계다. 각 단계는 한글 커밋으로 구분하고 정식 배포가 확정될 때만 버전 태그를 만든다.

## 브랜치 운영

| 이름 | 용도 | 통합 대상 |
|---|---|---|
| `main` | 검증된 최신 안정 소스 | 두 서버의 기본 브랜치 |
| `develop` | 다음 버전의 기능 통합 | main 또는 release 브랜치 |
| `feature/*` | 개별 기능 개발 | develop |
| `release/*` | 배포 후보 안정화 | main, 수정 사항은 develop에도 반영 |
| `hotfix/*` | main에서 분기한 긴급 수정 | main과 사용 중인 develop |

보조 브랜치는 필요할 때만 만든다. Git은 가장 최근에 커밋된 브랜치를 자동으로 `main`에 반영하지 않는다. 기본 브랜치 설정과 소스 병합은 별개다.

## 작업 절차

아래는 저장소 루트에서 실행하는 PowerShell 예시다. 명령이 실패하면 해당 단계에서 멈추고 원인을 확인한다. 사용자 승인 없이 외부로 푸시하지 않는다.

### 1. 원격과 작업 상태 확인

~~~powershell
git status --short --branch
git remote -v
git fetch origin --tags
git fetch github --tags
git log --left-right --oneline origin/main...github/main
git ls-remote --symref origin HEAD
git ls-remote --symref github HEAD
~~~

두 서버의 HEAD가 모두 `refs/heads/main`을 가리키고 이력 차이가 없는지 확인한다. 원격 차이가 있으면 누락된 커밋이나 일부 푸시 실패부터 조사한다. 기본 브랜치 변경은 해당 서버의 저장소 설정에서 처리한다.

### 2. 개발 브랜치와 한글 커밋

~~~powershell
git switch main
git pull --ff-only origin main
git switch -c develop
git switch -c feature/review-history
~~~

기존 로컬 develop이 있으면 `git switch develop`을 사용한다. Gitea에만 있는 브랜치는 `git switch --track origin/develop`으로 가져온다.

~~~powershell
git add -p
git diff --cached
git diff --cached --check
git commit -m "검토 이력에 후보별 테스트 결과 표시"
git switch develop
git merge --no-ff feature/review-history -m "검토 이력 개선 기능 통합"
~~~

새 파일은 `git add -- 파일경로`로 명시적으로 추가한다. 검증 명령은 [AGENTS.md](AGENTS.md)를 따른다.

### 3. 특정 브랜치를 main에 반영

예시는 로컬 develop을 대상으로 한다. 배포 후보 브랜치라면 `$source`를 `release/1.1.0`으로, 원격 브랜치라면 fetch 후 `origin/release/1.1.0`으로 지정한다.

~~~powershell
$source = "develop"
git switch main
git pull --ff-only origin main
git log --oneline "main..$source"
git diff --stat "main...$source"
git merge --no-ff --no-commit $source
git diff --cached
git diff --cached --check
~~~

병합할 변경이 없으면 여기서 종료한다. 충돌은 해결 후 해당 파일만 스테이징한다. 병합을 취소하려면 병합 진행 중에 `git merge --abort`를 사용한다. 검토와 테스트를 마치고 병합을 확정한다.

~~~powershell
git commit -m "검증한 개발 변경을 메인 브랜치에 반영"
~~~

정식 배포가 아닌 안정 변경은 승인 후 `git push origin main`, `git push github main` 순으로 반영한다. 정식 배포는 다음 절차를 따른다.

### 4. 정식 버전 배포

배포 후보에서 `main.go`의 `webVersion`, README와 배포 관련 버전 표기를 맞춘다. 최종 main 커밋에서 미커밋 변경이 없는지 확인하고 [배포 검사](README.md#배포-검사)를 실행한다. 아래 `v1.1.0`은 예시이며 기존 태그에 재사용하지 않는다.

~~~powershell
$tag = "v1.1.0"
git status --short --branch
git tag --list $tag
.\release.ps1 -Full
.\kiki-web.exe -version
git tag -a $tag main -m "KIKI Editor Web 1.1.0 정식 배포"
git push --atomic origin main "refs/tags/$tag"
git push --atomic github main "refs/tags/$tag"
~~~

태그 목록에 같은 이름이 있거나 검사에 실패하면 새 태그를 만들지 않는다. `--atomic`은 각 서버에서 브랜치와 태그를 함께 반영한다. 두 서버 간에는 동시 성공이 보장되지 않는다. 한쪽만 실패하면 성공한 쪽의 이력을 유지하고 차이를 확인한 뒤 실패한 서버에 같은 커밋과 태그를 다시 푸시한다.

### 5. 양쪽 반영 확인

~~~powershell
git rev-parse main
git rev-parse "refs/tags/$tag"
git rev-parse "refs/tags/$tag^{commit}"
foreach ($remote in "origin", "github") {
    git ls-remote --symref $remote HEAD refs/heads/main "refs/tags/$tag" "refs/tags/$tag^{}"
}
~~~

각 서버의 main은 로컬 main과, 태그 객체는 로컬 태그 객체와 일치해야 한다. 주석 태그의 `^{}` 행은 배포 커밋 ID다. 배포 직후에는 이 값도 main과 같아야 한다. 검증 후 배포 이력과 작업 결과를 기록한다.

## 이전 버전 조회와 수정

~~~powershell
git tag --list "v*" --sort=-version:refname
git switch --detach v1.0.0
git switch main
~~~

과거 버전을 별도로 수정하려면 `git switch -c hotfix/1.0.1 v1.0.0`으로 분기한다. 이미 공유된 변경을 되돌릴 때는 대상 커밋을 확인하고 `git revert`로 새 변경을 만든다. 병합 커밋은 유지할 부모를 먼저 확인한다. 공개 태그와 공유 브랜치 이력을 덮어쓰지 않는다.

CORE 5~6 비공개 로컬 검증 · 표시 버전 1.0.0. Windows Desktop x64 SHA-256 `0B4B9CB420399B429062FB7108C957D18FE18560D040DCBBF36AB32EBA0D9A8A`, Rocky-9 WSL Linux amd64 Go 실행 파일 SHA-256 `BAC6A958E32E625890A33D5F7148667E31D3EE39786636027D258A9A72256F23`. 양쪽 플랫폼 설치·업데이트·롤백, 권한과 복구 충돌을 검증했다. 정식 태그 및 원격 배포 기록은 기존 상태를 유지한다.

## 커뮤니티 웹 1.0.1

- 대상 커밋은 주석 태그 v1.0.1이 가리키는 커밋이다. 이전 기준은 양쪽 main의 913ee92다.
- 웹 에디터 Windows x64·Linux amd64 패키지와 SHA-256 및 한·영 문서를 제공한다. Windows와 Rocky-9 WSL의 설치·업데이트·롤백을 검증했다.
- 배포 대상은 Gitea와 GitHub main 및 v1.0.1 릴리스다. GitHub은 공개 다운로드용이며 Gitea 다운로드에는 저장소 접근 권한이 필요하다.

## 커뮤니티 터미널 v1.1.0

- 배포 커밋은 v1.1.0 주석 태그가 가리키는 커밋이다. 기준은 양쪽 main의 웹 v1.0.1이다.
- Linux amd64 압축 파일 SHA-256 `7c4d82eff319e27810ba418af77a7dd73e7507ad0da036d341d25f04540fba49`.
- Ubuntu 신규 컨테이너 설치·업데이트·롤백과 실제 모델의 변경 제안·요구사항 검토·명시적 승인 저장을 검증했다.
- GitHub 공개 다운로드 및 Gitea 비공개 다운로드. 프로젝트 사이트는 main의 docs에서 게시한다.

## 커뮤니티 Windows 데스크톱 v1.2.0-beta.1

- v1.2.0-beta.1 주석 태그가 가리키는 Windows x64 베타 배포다. SHA-256은 c6e4ec0aa44b44c73fe3f24c16a559141f130f45b7125a0de85f7dd38b1cd39f.
- 깨끗한 Windows 11의 WebView2, 한글 IME, 설치·업데이트·롤백과 실제 모델 검토·승인 저장을 확인했다.
- GitHub 공개와 Gitea 비공개 프리릴리스로 게시하고 프로젝트 사이트에서 베타로 표시한다.

## Linux 데스크톱 v1.2.0-beta.2

- 공개 기준은 Windows 데스크톱 v1.2.0-beta.1이다. Linux x64 tar.gz SHA-256은 71a2b8e57baa33b481fba3f39bd053a7e3c96f84b7380609470f040dedadb297.
- 깨끗한 Ubuntu 24.04에서 X11·Wayland·IBus 한글 입력과 설치·업데이트·롤백을 검증했다.
- GitHub 공개와 Gitea 비공개 프리릴리스로 배포한다.
