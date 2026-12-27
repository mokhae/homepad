package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeSource struct {
	calls int
	err   error
}

func (f *fakeSource) fetch(context.Context, place) (*weather, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &weather{}, nil
}

func TestCacheKeepsLastValueOnFailure(t *testing.T) {
	now := time.Unix(0, 0)
	src := &fakeSource{}
	c := &weatherCache{src: src, ttl: 10 * time.Minute, retry: time.Minute, now: func() time.Time { return now }}
	first, _ := c.get(context.Background())
	c.get(context.Background())
	if src.calls != 1 {
		t.Fatalf("ttl 안에서 %d번 호출", src.calls)
	}
	src.err = errors.New("끊김")
	now = now.Add(11 * time.Minute)
	got, err := c.get(context.Background())
	if err == nil || got != first {
		t.Fatalf("실패 시 마지막 값을 유지해야 함: %v %v", got, err)
	}
	c.get(context.Background())
	if src.calls != 2 {
		t.Fatalf("재시도 대기 중 호출됨: %d", src.calls)
	}
	src.err = nil
	now = now.Add(2 * time.Minute)
	if _, err := c.get(context.Background()); err != nil || src.calls != 3 {
		t.Fatalf("재시도 실패: %v %d", err, src.calls)
	}
}

func TestOpenMeteoConvert(t *testing.T) {
	var hours, temps, codes, rain, isday []string
	base := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 72; i++ {
		hours = append(hours, `"`+base.Add(time.Duration(i)*time.Hour).Format("2006-01-02T15:04")+`"`)
		b, _ := json.Marshal(float64(i))
		temps, codes, rain, isday = append(temps, string(b)), append(codes, "3"), append(rain, "null"), append(isday, "1")
	}
	j := func(s []string) string { return "[" + strings.Join(s, ",") + "]" }
	body := `{"current":{"time":"2026-12-27T09:45","temperature_2m":-2.5,"weather_code":3,"is_day":1},
	"hourly":{"time":` + j(hours) + `,"temperature_2m":` + j(temps) + `,"weather_code":` + j(codes) + `,"precipitation_probability":` + j(rain) + `,"is_day":` + j(isday) + `},
	"daily":{"time":["2026-12-26","2026-12-27","2026-12-28"],"temperature_2m_max":[1,2,null]}}`
	mux := http.NewServeMux()
	mux.HandleFunc("/f", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) })
	s := httptest.NewServer(mux)
	defer s.Close()

	w, err := (&openMeteo{s.Client(), s.URL + "/f", s.URL + "/a"}).fetch(context.Background(), place{})
	if err != nil {
		t.Fatal(err)
	}
	if w.Hours[0].Time != "2026-12-27T09:00" || len(w.Hours) != 25 {
		t.Fatalf("시간별 예보 시작/길이: %s %d", w.Hours[0].Time, len(w.Hours))
	}
	if *w.Yesterday != 9 || *w.Hours[0].Temp != 33 {
		t.Fatalf("어제 기온 %v, 지금 %v", *w.Yesterday, *w.Hours[0].Temp)
	}
	if len(w.Days) != 2 || w.Days[0].Date != "2026-12-27" || w.Days[1].High != nil {
		t.Fatalf("일별 예보: %+v", w.Days)
	}
	if w.PM10 != nil {
		t.Fatal("미세먼지 실패는 null이어야 함")
	}
}

func TestConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if cfg, err := loadConfig(p); err != nil || cfg.place.Name != "용인" {
		t.Fatalf("기본 설정: %+v %v", cfg, err)
	}
	if cfg, err := loadConfig(p); err != nil || cfg.Port != 8090 {
		t.Fatalf("만든 파일 다시 읽기: %+v %v", cfg, err)
	}
	for body, ok := range map[string]bool{
		"\xef\xbb\xbf" + `{"city":"부산"}`:                      true,
		`{"city":"우리 공장","lat":36.1,"lon":128.3}`:             true,
		`{"city":"없는곳"}`:                                      false,
		`{"city":"우리 공장","lat":36.1}`:                         false,
		`{"extraHolidays":[{"date":"2027/1/1","name":"휴무"}]}`: false,
	} {
		os.WriteFile(p, []byte(body), 0o644)
		if _, err := loadConfig(p); (err == nil) != ok {
			t.Errorf("%s → %v", body, err)
		}
	}
}

func TestCalendarHasSubstituteAndExtraHolidays(t *testing.T) {
	cfg := config{Port: 1, City: "서울", ExtraHolidays: []holiday{{"2027-08-02", "여름휴가"}}}
	if err := cfg.resolve(); err != nil {
		t.Fatal(err)
	}
	h, err := newHandler("", cfg, demoSource{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/calendar", nil))
	var cal calendarData
	if err := json.Unmarshal(rec.Body.Bytes(), &cal); err != nil {
		t.Fatal(err)
	}
	// 2027년 월력요항 기준 대체공휴일
	for _, d := range []string{"2027-02-09", "2027-05-03", "2027-07-19", "2027-08-16", "2027-10-04", "2027-10-11", "2027-12-27"} {
		if n := cal.Holidays[d]; len(n) != 1 || !strings.Contains(n[0], "대체공휴일") {
			t.Errorf("%s: %v", d, n)
		}
	}
	if n := cal.Holidays["2027-08-02"]; len(n) != 1 || n[0] != "여름휴가" {
		t.Errorf("추가 휴일: %v", n)
	}
}

func TestPickPlaceOnMap(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/f", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("timezone") != "auto" {
			t.Errorf("timezone=%s", r.URL.Query().Get("timezone"))
		}
		w.Write([]byte(`{"timezone":"Europe/Paris","utc_offset_seconds":3600,"current":{"temperature_2m":7.5}}`))
	})
	mux.HandleFunc("/r", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("lat") == "0.0000" {
			w.Write([]byte(`{"error":"Unable to geocode"}`))
			return
		}
		w.Write([]byte(`{"address":{"city":"파리","state":"일드프랑스","country":"프랑스"}}`))
	})
	s := httptest.NewServer(mux)
	defer s.Close()

	path := filepath.Join(t.TempDir(), "config.json")
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	// 실행 중에 손으로 추가한 휴일이 지역 저장으로 사라지면 안 된다.
	os.WriteFile(path, []byte(`{"city":"용인","extraHolidays":[{"date":"2027-08-02","name":"여름휴가"}]}`), 0o644)
	h, err := newHandler(path, cfg, demoSource{}, &onlineLocator{&openMeteo{client: s.Client(), forecastURL: s.URL + "/f"}, s.URL + "/r"})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, url, ctype, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", ctype)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	const js = "application/json"

	if _, m := do("GET", "/api/locate?lat=0&lon=0", "", ""); m["name"] != "0.00, 0.00" {
		t.Errorf("지명이 없는 곳: %v", m)
	}
	if code, _ := do("GET", "/api/locate?lat=99&lon=0", "", ""); code != 400 {
		t.Errorf("잘못된 좌표: %d", code)
	}
	_, m := do("GET", "/api/locate?lat=48.85&lon=2.35", "", "")
	if m["name"] != "파리" || m["region"] != "일드프랑스, 프랑스" || m["timezone"] != "Europe/Paris" {
		t.Fatalf("locate: %v", m)
	}
	body, _ := json.Marshal(m)
	if code, _ := do("POST", "/api/place", "text/plain", string(body)); code != 400 {
		t.Errorf("JSON이 아닌 요청이 통과함: %d", code)
	}
	if code, _ := do("POST", "/api/place", js, `{"name":"x","timezone":"Nope/Zone"}`); code == 200 {
		t.Error("없는 시간대가 통과함")
	}
	if code, m := do("POST", "/api/place", js, string(body)); code != 200 {
		t.Fatalf("저장: %d %v", code, m)
	}
	_, set := do("GET", "/api/settings", "", "")
	_, wx := do("GET", "/api/weather", "", "")
	if set["place"] != "파리" || set["utcOffset"] == float64(9*3600) || wx["placeId"] != set["placeId"] {
		t.Errorf("settings=%v weather=%v", set, wx["placeId"])
	}
	saved, err := loadConfig(path)
	if err != nil || saved.place.Timezone != "Europe/Paris" || len(saved.ExtraHolidays) != 1 {
		t.Errorf("저장된 설정: %+v %v", saved, err)
	}
}
