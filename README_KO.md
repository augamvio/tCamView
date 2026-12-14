# tCamView v2.0.1

**tCamView는 교육용으로 개발된 간편한 웹캠 뷰어입니다.** 강의, 발표, 실험 시연 등에서 웹캠 영상을 다른 프로그램 화면 위에 띄워 놓고 사용할 수 있습니다.

[다운로드 (GitHub Releases)](https://github.com/augamvio/tCamView/releases) · [English](README.md) · [단축키 안내](ShortCut.txt)

다음은 tCamView의 주요 기능을 보여주는 사용 예시입니다.

![tCamView 기능 예시 1](https://github.com/augamvio/tCamView/raw/main/image1.jpg)  
![tCamView 기능 예시 2](https://github.com/augamvio/tCamView/raw/main/image2.jpg)  
![tCamView 기능 예시 3](https://github.com/augamvio/tCamView/raw/main/image3.jpg)  
![tCamView 기능 예시 4](https://github.com/augamvio/tCamView/raw/main/image4.jpg)  

## 사용 방법

Windows 11(x64)에서 사용할 수 있으며, 별도의 실행 환경(런타임)을 설치할 필요가 없습니다. 카메라 영상뿐만 아니라 클립보드에 복사된 이미지도 표시할 수 있습니다.

다음 두 가지 배포 방식 중 **하나**를 선택합니다.

- **ZIP (설치 없이 사용):** 압축을 모두 풀고 `tCamView.exe`를 실행합니다.
- **Installer (설치형):** `tCamView_2.0.1_Setup_x64.exe`를 실행하고 안내에 따라 설치합니다. 처음 설치할 때 바탕화면 바로가기 만들기가 기본으로 선택되어 있으며, 시작 메뉴에서도 tCamView를 실행할 수 있습니다.

설치 또는 업데이트 전에는 실행 중인 모든 tCamView 창을 닫습니다. 기존 v1.x 버전이 설치되어 있다면 먼저 제거합니다.

1. tCamView를 실행하고 웹캠을 연결합니다.
2. **영상 창에서 마우스 오른쪽 버튼을 클릭**하면 메뉴가 나타납니다. **Video Capture Devices**에서 카메라를 선택하고, 필요한 경우 **Video Resolutions**에서 해상도, 프레임 속도(FPS), 영상 포맷을 선택합니다.
3. 마우스로 창을 원하는 위치에 옮깁니다. **T** 키로 항상 위에 표시(Always on Top) 기능을 켜거나 끌 수 있으며, **E**, **R**, **W** 키로 창 모양을 변경할 수 있습니다. **N** 또는 **Esc** 키를 누르면 일반 창으로 돌아갑니다.
4. **I** 또는 **Ctrl+C** 키로 현재 이미지를 복사한 뒤 PowerPoint, 그림판 등 다른 프로그램에 붙여넣습니다. 화면에 보이는 영역을 복사하려면 **S** 키를 누릅니다.
5. **G** 또는 **Ctrl+V** 키로 클립보드에 복사된 이미지를 tCamView에 표시할 수 있습니다. 예를 들어, **Win+Shift+S** 키로 화면의 일부를 캡처한 후 tCamView에 붙여넣을 수 있습니다. **Space** 키를 누르면 카메라 영상이 다시 표시됩니다.
6. **Q** 키로 프로그램을 종료합니다. 전체 단축키는 [ShortCut.txt](ShortCut.txt)를 참고하세요.

![tCamView 메뉴](https://github.com/augamvio/tCamView/raw/main/image5.jpg)  

*v2.0.0: 마우스 오른쪽 버튼 메뉴와 Window Styles 하위 메뉴.*

## 주요 기능

v1.3.7의 익숙한 기능과 단축키를 유지했습니다.

### 4가지 영상 표시 모드 (Picture Size Modes)

- **Zoom [Z]:** 영상의 가로세로 비율을 유지하면서 전체 영상이 창 안에 들어오도록 표시합니다.
- **Stretch [X]:** 영상의 가로세로 비율과 관계없이 창 전체를 채웁니다.
- **Center [C]:** 영상의 크기를 변경하지 않고 창의 중앙에 표시합니다. 창이 영상보다 작으면 영상의 중앙 부분만 표시됩니다.
- **Alt.Stretch [A]:** 영상의 가로세로 비율을 유지하면서 창을 가득 채웁니다. 창을 벗어나는 부분은 잘라서 표시합니다.

카메라 영상과 클립보드 이미지의 영상 표시 모드는 독립적으로 관리됩니다. 클립보드 이미지 표시 모드로 전환할 때는 Stretch가 기본으로 적용됩니다. 클립보드 이미지를 표시할 때는 창 제목에 `clipboard`가 표시됩니다.

### 5가지 창 모양 (Window Styles)

- Normal Border [N 또는 Esc]: 일반 창
- Borderless Ellipse [E]: 테두리 없는 타원형 창
- Borderless Rectangle [R]: 테두리 없는 사각형 창
- Rounded Rectangle [W]: 테두리 없는 둥근 사각형 창
- Full Screen [F]: 전체 화면 전환

창 내부를 마우스 왼쪽 버튼으로 드래그하면 창을 이동할 수 있습니다(전체 화면 제외). **P/M** 키로 가로세로 비율을 유지하면서 창 크기를 확대/축소할 수 있습니다. v2에서는 테두리 없는 창의 가장자리를 드래그해 크기를 조절할 수도 있습니다. **Shift** 키를 누른 채 드래그하면 기존 가로세로 비율이 유지됩니다.

### 영상 반전 및 투명도 조절 (Image Flipping and Opacity Control)

- **H / V:** 카메라 영상의 좌우/상하 반전 (켜기/끄기)
- **↑ / ↓:** 불투명도 증가/감소
- **→ / ←:** 불투명도 100%/최솟값(기본 20%)
- **T:** 항상 위에 표시(Always on Top) 켜기/끄기

**Preferences → Minimum opacity**에서 1%, 10%, 20%, 30%를 선택할 수 있습니다(기본 20%). 1%는 거의 보이지 않는 단계입니다(Alpha 1, 실제 약 0.4%). 창에 포커스가 있을 때 → 키를 누르면 100%로 돌아옵니다.

### 클립보드 및 캡처 (Clipboard and Capture)

| 단축키 | 기능 |
|---|---|
| I 또는 Ctrl+C | 현재 이미지 복사(원본 영상 크기, 카메라 영상에만 반전 설정 적용) |
| G 또는 Ctrl+V | 클립보드 이미지를 창에 표시 |
| Space | 클립보드 이미지 표시 상태에서 카메라 영상으로 복귀 |
| S | 화면에 보이는 영역 복사 |
| D | 지연 캡처(기본 5초) |

**Preferences → Capture delay**에서 지연 시간을 3초, 5초 또는 10초로 설정하고, **Preferences → Delayed capture source**에서 카메라 이미지(Camera image) 또는 화면(Screen)을 선택할 수 있습니다.

화면(Screen) 캡처는 실제 화면의 사각형 영역을 복사하므로 타원형 창 등의 바깥 배경이나 겹쳐 있는 다른 창이 포함될 수 있습니다. 반면 카메라 이미지(Camera image) 캡처는 창 모양이나 크기와 관계없이 웹캠에서 얻은 원본 크기의 영상을 복사합니다(좌우·상하 반전 설정은 적용).

### 영상 확대/축소, 창 크기 조절 및 다중 카메라

- **Page Up / Page Down:** 창 크기는 유지하면서 카메라 영상 확대/축소(Crop)
- **P / M:** 창 자체의 크기 확대/축소
- **L / Q:** 창 최소화/프로그램 종료
- tCamView를 여러 번 실행하면 서로 다른 카메라의 영상을 여러 창에 띄울 수 있습니다. 동시에 사용할 수 있는 실제 카메라의 수는 장치, 드라이버 및 USB 대역폭에 따라 달라집니다.

### 영상 크기 변환 품질 (Image Scaling Quality)

**Preferences → Scaling quality**에서 영상 확대·축소 품질을 선택할 수 있습니다.

- **Fast:** 처리 속도 우선
- **Moderate (기본값):** 영상 축소 시 고품질 처리
- **High:** 영상 확대 및 축소 시 고품질 처리

## v2.0.1에서 개선된 점

- 우클릭 메뉴에서 화면 캡처 시 메뉴 잔상이 포함되지 않도록 캡처 처리 개선
- 화면 캡처 메뉴 명칭을 문서와 일치하도록 변경
- 시작 시 설정 초기화 옵션(`-r` 또는 `--reset-settings`) 추가
- 거의 투명한 최소 불투명도 1% 옵션 추가
- 좌우·상하 반전 시 영상 가장자리에 검은 줄이 나타나는 문제 수정

## v2.0.0에서 개선된 점

- 기존 사용 방식과 단축키를 유지하면서 별도의 런타임 설치가 필요 없는 단일 Windows x64 실행 파일로 새롭게 개발
- 카메라가 지원하는 해상도, 프레임 속도(FPS), 영상 포맷(MJPG, YUY2 등) 선택
- 테두리 없는 창의 가장자리를 마우스로 드래그하여 크기 조절(Shift 키를 누른 채 드래그하면 가로세로 비율 유지)
- 카메라 영상과 클립보드 이미지의 영상 표시 모드를 독립적으로 관리
- 영상 확대·축소 품질 선택 기능 추가(Fast, Moderate, High)
- 지연 캡처 시 대기 시간(3/5/10초)과 캡처 대상(카메라 영상 또는 화면) 선택
- 창 크기, 위치 및 카메라 설정(해상도, FPS, 영상 포맷 등) 저장 기능 추가(저장 여부 선택 가능)
- 다중 카메라 관리 및 카메라나 드라이버의 응답이 멈췄을 때의 복구 기능 개선

## 설정 및 문제 해결

**Preferences → Save settings on exit**(종료 시 설정 저장)는 기본적으로 켜져 있습니다. 처음 실행한 창(Primary)에서 모든 창에 공통으로 적용되는 이 옵션을 변경할 수 있습니다. 옵션이 켜져 있으면 정상 종료할 때 Primary 창은 일반 설정을, 각 창은 정상 동작이 확인된 자신의 카메라 영상 모드를 저장합니다. 옵션이 꺼져 있으면 이전 설정은 불러오되 새로 변경한 사용자 설정은 저장하지 않습니다.

클립보드 이미지 표시 상태에서 변경한 일반 설정을 저장하려면 카메라 영상으로 돌아온 후 종료합니다. Primary 창에서 **Reset to Defaults**를 선택하면 다음 실행 시 기본 설정이 적용됩니다.

설정을 초기화하고 기본 설정으로 시작하려면 모든 tCamView 창을 닫은 후 `tCamView.exe -r`(또는 `tCamView.exe --reset-settings`)을 실행합니다. 저장된 설정과 카메라 모드 및 복구 기록이 초기화되며, 종료 시 설정 저장 기능이 켜집니다. 로그는 보존됩니다. 초기화가 거부되면 남아 있는 tCamView 프로세스를 종료한 후 다시 실행합니다.

카메라가 목록에 나타나지 않으면 **Video Capture Devices → Rescan cameras**를, 해상도 목록이 나타나지 않으면 **Video Resolutions → Refresh Video Formats**를 선택합니다. 영상 모드 변경에 실패하면 다른 해상도, 프레임 속도 또는 영상 포맷을 선택해 보세요. USB 대역폭이나 드라이버의 제약으로 목록에 표시된 영상 모드도 정상적으로 동작하지 않을 수 있습니다. 카메라를 사용 중인 다른 프로그램을 닫고, 여러 카메라를 사용하는 경우에는 서로 다른 USB 컨트롤러에 연결해 보세요.

문제가 계속되면 **Video Capture Devices → Troubleshooting → Reconnect Camera**를 선택하여 카메라를 다시 연결합니다. **Reset Camera Device...**(지원되는 USB 장치에 한함)를 실행할 때는 관리자 권한 승인이 필요할 수 있습니다. 모든 드라이버 장애가 복구되는 것은 아닙니다.

설치판은 Windows 설정 → 앱 → 설치된 앱 → tCamView에서 제거할 수 있습니다. 제거할 때 진단 로그와 저장된 설정의 삭제 여부를 각각 선택할 수 있습니다. ZIP판은 압축을 푼 파일을 삭제하면 됩니다. ZIP판과 설치판은 사용자 설정을 공유합니다.

## 기술 참고 사항

v2는 Go, Win32 및 DirectShow를 사용하며, 카메라 캡처는 별도의 작업 프로세스(Capture Worker)에서 처리합니다. 카메라 영상을 표시하는 창 하나당 두 개의 tCamView 프로세스가 나타나는 것은 정상입니다.

선택 가능한 프레임 속도(FPS)는 카메라의 지원 정보와 정상 동작이 검증된 영상 모드를 기반으로 구성됩니다. 설정은 `%APPDATA%\tCamView`에 저장됩니다.

진단 로그가 필요한 경우 `tCamView.exe --debug`로 실행합니다. 로그는 `%LOCALAPPDATA%\tCamView\logs`에 저장됩니다(실행당 최대 16 MiB).

## 라이선스 및 감사의 글

Copyright © 2020–2026 Sung Deuk Kim. GNU GPLv3 라이선스로 배포합니다. [LICENSE.txt](LICENSE.txt), [gpl-3.0.txt](gpl-3.0.txt)를 참고하세요. Go 런타임 및 라이브러리 관련 고지는 [GO-LICENSE.txt](GO-LICENSE.txt), [GO-PATENTS.txt](GO-PATENTS.txt)에 있습니다. 각 배포 버전에 해당하는 전체 소스코드는 별도로 제공합니다.

기존 v1.x에서 사용했던 AForge.NET DLL은 v2에서 사용하지 않습니다. AForge.NET 개발자, Go 프로젝트 기여자 및 Inno Setup 개발자에게 감사드립니다.

tCamView v2의 개발 및 문서 작성에는 AI 도구의 도움을 활용하였습니다.

프로젝트: https://github.com/augamvio/tCamView
