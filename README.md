# homepad

iPad Air 2의 사파리에서 여는 벽걸이 대시보드입니다. 홈(시계, 날짜, 날씨), 달력, 지역 선택 지도로 되어 있습니다.
서버 없이 GitHub Pages에서 바로 열립니다: https://mokhae.github.io/homepad/

## 아이패드 설정

1. 사파리에서 위 주소를 엽니다.
2. 공유 버튼 > "홈 화면에 추가"를 누르고, 홈 화면 아이콘으로 다시 열면 주소창 없이 전체 화면이 됩니다.
3. 설정 > 디스플레이 및 밝기 > 자동 잠금을 "안 함"으로 바꿉니다. Safari 15에는 웹 페이지가 화면 꺼짐을 막는 기능이 없어 이 설정이 필요합니다.

## 조작

- 좌우로 밀기 또는 아래 버튼: 홈과 달력 전환
- 달력에서 위아래로 밀기 또는 화살표: 달 이동 (3분 동안 만지지 않으면 이번 달로 복귀)
- 지역: 지도를 누르고 "이 지역으로 바꾸기"를 누르면 그곳의 날씨와 현지 시각으로 바뀝니다. 선택은 그 기기에만 저장됩니다. 공휴일은 어느 지역에서나 한국 기준입니다.
- 해가 뜨면 밝은 화면, 해가 지면 어두운 화면으로 바뀝니다.

인터넷이 끊겨도 시계와 달력은 계속 나오고, 날씨는 마지막으로 받은 값과 멈춘 시간을 표시합니다.

## 설정 바꾸기

`docs/config.json`을 고쳐 올리면 몇 분 뒤 GitHub Pages에 배포되고, 켜 둔 화면은 30분 안에 스스로 새로고침합니다.

```json
{
  "place": { "name": "용인", "lat": 37.2411, "lon": 127.1776, "utcOffset": 32400 },
  "clock24h": false,
  "extraHolidays": [{ "date": "2027-08-02", "name": "여름휴가" }]
}
```

- `place`: 지도에서 고른 적이 없는 기기에 보여 줄 지역. `utcOffset`은 초 단위이며 한국은 32400입니다.
- `extraHolidays`: 회사 휴무일이나 새로 지정된 임시공휴일. 이 저장소와 페이지는 공개되므로 남이 봐도 되는 내용만 적습니다.

## 데이터

- 날씨와 미세먼지: [Open-Meteo](https://open-meteo.com/). 무료 API는 비상업용입니다. 미세먼지는 예측 모델 값이라 에어코리아 측정소 값과 다를 수 있습니다.
- 지도와 지명: [OpenStreetMap](https://www.openstreetmap.org/copyright) 공개 서버. 지도 화면은 [Leaflet](https://leafletjs.com/)(BSD-2-Clause)입니다.
- 공휴일과 음력: 2025~2035년분이 `docs/calendar.json`에 있습니다. `pip install holidays korean_lunar_calendar` 후 `python tools/calendar_data.py docs/calendar.json`으로 다시 만듭니다.

회사나 고객사에 설치한다면 날씨와 지도 서비스를 상업용으로 바꿔야 합니다.

## 개발

빌드 과정이 없는 HTML/CSS/ES5입니다.

```
python -m http.server 8090 -d docs    # http://localhost:8090
node --test test/data.test.js
```

화면 구성은 [hzqtc/glance](https://github.com/hzqtc/glance)를 참고했고, 그 저장소에 라이선스 표시가 없어 코드는 가져오지 않고 새로 작성했습니다.
