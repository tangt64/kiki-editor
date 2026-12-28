# KIKI Editor Desktop 1.2.0-beta.1

한국어 · [English](README.en.md)

Windows x64와 [Microsoft Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/#download-section)이 필요합니다. 런타임이 없으면 Microsoft에서 설치한 뒤 아래 절차를 실행하세요.

1. 내려받은 ZIP의 SHA-256을 릴리스에 제공된 체크섬과 대조하고 새 폴더에 압축을 풉니다.
2. 그 폴더에서 `.\setup.ps1 -Action Install`을 실행합니다.
3. 시작 메뉴의 **KIKI Editor**를 실행해 파일이나 프로젝트 폴더를 엽니다.

새 버전의 압축을 푼 폴더에서 앱을 종료하고 `.\setup.ps1 -Action Update`를 실행합니다. 직전 실행 파일 복원은 `.\setup.ps1 -Action Rollback`, 제거는 `.\setup.ps1 -Action Remove`를 사용합니다. 프로젝트는 설치 폴더 밖에 보관하세요.

모델 연결에는 사용자 환경의 `KIKI_URL`, `KIKI_MODEL`, 선택적 `KIKI_REVIEW_MODEL` 및 서비스가 요구하는 키를 사용합니다. 설정 변경 후 앱을 다시 시작하세요. 전송할 파일을 확인한 뒤 생성과 요구사항 검토를 실행하세요. 변경 비교에서 최종 확인을 거쳐 승인하면 저장됩니다.
