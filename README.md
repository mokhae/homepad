# 구형 아이패드 대시보드

iPad Air 2의 사파리에서 여는 벽걸이 화면입니다. 홈(시계, 날짜, 날씨), 달력, 지역 선택 지도 페이지가 있습니다.
PC에서 Go 실행 파일 하나를 켜 두면 같은 공유기에 연결된 아이패드가 접속합니다.

## 설치

1. `ipad-dashboard.exe`를 원하는 폴더에 두고 실행합니다. 서명되지 않은 파일이라 Windows가 경고하면 "추가 정보 > 실행"을 누릅니다.
   Mac이면 터미널에서 zip을 푼 폴더로 이동해 아래처럼 실행합니다. M1 이후 Mac은 `mac-arm64`, 인텔 Mac은 `mac-intel`입니다.
   ```
   xattr -d com.apple.quarantine ipad-dashboard-mac-arm64
   chmod +x ipad-dashboard-mac-arm64
   ./ipad-dashboard-mac-arm64
   ```
2. 방화벽 창이 뜨면 허용합니다. Windows에서는 "개인 네트워크"를 고릅니다.
3. 창에 나온 주소(예: `http://192.168.0.10:8090`)를 아이패드 사파리에서 엽니다.
4. 공유 버튼 > "홈 화면에 추가"를 누르고, 홈 화면 아이콘으로 다시 열면 주소창 없이 전체 화면이 됩니다.
5. 아이패드의 설정 > 디스플레이 및 밝기 > 자동 잠금을 "안 함"으로 바꿉니다. Safari 15에는 웹 페이지가 화면 꺼짐을 막는 기능이 없어 이 설정이 필요합니다.

Windows에서 PC를 켤 때 자동으로 시작하려면 `Win+R`에 `shell:startup`을 입력하고, 열린 폴더에 exe의 바로 가기를 넣습니다.
PC의 IP가 바뀌면 아이패드 주소도 바뀌므로 공유기에서 PC에 고정 IP를 할당해 두는 편이 좋습니다.

## 조작

- 좌우로 밀기 또는 아래 버튼: 홈과 달력 전환
- 달력에서 위아래로 밀기 또는 화살표: 달 이동 (3분 동안 만지지 않으면 이번 달로 복귀)
- 지역: 지도를 누르고 "이 지역으로 바꾸기"를 누르면 그곳의 날씨와 현지 시각으로 바뀝니다. 선택은 `config.json`에 저장되어 접속한 모든 기기에 적용됩니다. 공휴일은 어느 지역에서나 한국 기준입니다.
- 해가 뜨면 밝은 화면, 해가 지면 어두운 화면으로 바뀝니다.

## 설정

처음 실행하면 exe 옆에 `config.json`이 생깁니다. 고친 뒤 프로그램을 다시 시작합니다.

```json
{
  "port": 8090,
  "city": "용인",
  "clock24h": false,
  "extraHolidays": [{ "date": "2027-08-02", "name": "여름휴가" }]
}
```

- `city`: 주요 도시 이름. 목록에 없는 곳은 `"city": "우리 공장", "lat": 36.12, "lon": 128.34`처럼 좌표를 함께 적습니다. 지도에서 고르면 자동으로 채워집니다.
- `timezone`: 해외라면 `"Europe/Paris"`처럼 적습니다. 없으면 한국 시각입니다.
- `extraHolidays`: 회사 휴무일이나 새로 지정된 임시공휴일

## 데이터

- 날씨와 미세먼지는 [Open-Meteo](https://open-meteo.com/)에서 10분마다 가져옵니다. 무료 API는 비상업용이므로 회사나 고객사에 설치할 때는 유료 플랜이나 기상청 API로 바꿔야 합니다. 바꿀 곳은 `weather.go`의 `weatherSource`입니다.
- 미세먼지는 예측 모델 값이라 에어코리아 측정소 값과 다를 수 있습니다.
- 지도와 지명은 [OpenStreetMap](https://www.openstreetmap.org/copyright)의 공개 서버를 씁니다. 여러 대에 설치하는 상업용이라면 별도 지도 서비스로 바꿔야 합니다. 지도 화면은 [Leaflet](https://leafletjs.com/)(BSD-2-Clause)입니다.
- 공휴일과 음력은 2025~2035년분이 들어 있습니다. 이후 지정되는 임시공휴일은 `extraHolidays`에 적습니다.

## 개발

Go 표준 라이브러리만 쓰며, 화면은 빌드 과정이 없는 HTML/CSS/ES5입니다.

```
go run . -demo                              # 인터넷 없이 예시 날씨로 확인
go test ./...
./build.sh                                  # Windows, macOS 실행 파일을 dist/에 생성
```

화면 구성은 [hzqtc/glance](https://github.com/hzqtc/glance)를 참고했고, 그 저장소에 라이선스 표시가 없어 코드는 가져오지 않고 새로 작성했습니다.
