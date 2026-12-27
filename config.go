package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"
)

type place struct {
	Name     string
	Lat      float64
	Lon      float64
	Timezone string // 예: Asia/Seoul
}

// id는 화면이 들고 있는 날씨가 지금 지역의 것인지 구별하는 데 쓴다.
func (p place) id() string { return fmt.Sprintf("%.4f,%.4f", p.Lat, p.Lon) }

func validCoord(lat, lon float64) bool {
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

type holiday struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

type config struct {
	Port          int       `json:"port"`
	City          string    `json:"city"`
	Lat           *float64  `json:"lat,omitempty"`
	Lon           *float64  `json:"lon,omitempty"`
	Timezone      string    `json:"timezone,omitempty"`
	Clock24h      bool      `json:"clock24h"`
	ExtraHolidays []holiday `json:"extraHolidays"`

	place place
}

var cities = map[string][2]float64{
	"서울": {37.5665, 126.9780}, "부산": {35.1796, 129.0756}, "대구": {35.8714, 128.6014},
	"인천": {37.4563, 126.7052}, "광주": {35.1595, 126.8526}, "대전": {36.3504, 127.3845},
	"울산": {35.5384, 129.3114}, "세종": {36.4800, 127.2890}, "수원": {37.2636, 127.0286},
	"성남": {37.4200, 127.1267}, "용인": {37.2411, 127.1776}, "고양": {37.6584, 126.8320},
	"안산": {37.3219, 126.8309}, "안양": {37.3943, 126.9568}, "화성": {37.1995, 126.8312},
	"평택": {36.9921, 127.1129}, "시흥": {37.3800, 126.8029}, "김포": {37.6153, 126.7156},
	"파주": {37.7600, 126.7800}, "이천": {37.2723, 127.4350}, "춘천": {37.8813, 127.7298},
	"원주": {37.3422, 127.9202}, "강릉": {37.7519, 128.8761}, "청주": {36.6424, 127.4890},
	"충주": {36.9910, 127.9259}, "천안": {36.8151, 127.1139}, "아산": {36.7898, 127.0018},
	"전주": {35.8242, 127.1480}, "군산": {35.9677, 126.7366}, "목포": {34.8118, 126.3922},
	"여수": {34.7604, 127.6622}, "순천": {34.9506, 127.4872}, "포항": {36.0190, 129.3435},
	"구미": {36.1195, 128.3446}, "경주": {35.8562, 129.2247}, "창원": {35.2281, 128.6811},
	"김해": {35.2285, 128.8894}, "진주": {35.1800, 128.1076}, "제주": {33.4996, 126.5312},
}

// loadConfig는 설정 파일을 읽는다. 파일이 없으면 기본값으로 만들어 준다.
func loadConfig(path string) (config, error) {
	cfg := config{Port: 8090, City: "용인", ExtraHolidays: []holiday{}}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := saveConfig(path, cfg); err != nil {
			return cfg, err
		}
	case err != nil:
		return cfg, err
	default:
		b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) // 메모장이 붙이는 BOM
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, cfg.resolve()
}

func (c *config) resolve() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port %d는 쓸 수 없는 값입니다", c.Port)
	}
	for _, h := range c.ExtraHolidays {
		if _, err := time.Parse("2006-01-02", h.Date); err != nil || h.Name == "" {
			return fmt.Errorf("extraHolidays 항목 %q %q: 날짜는 2027-01-31 형식이고 이름이 있어야 합니다", h.Date, h.Name)
		}
	}
	tz := c.Timezone
	if tz == "" {
		tz = "Asia/Seoul"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return fmt.Errorf("timezone %q를 알 수 없습니다", tz)
	}
	if (c.Lat == nil) != (c.Lon == nil) {
		return errors.New("lat와 lon은 함께 적어야 합니다")
	}
	if c.Lat != nil {
		if !validCoord(*c.Lat, *c.Lon) {
			return errors.New("lat 또는 lon이 범위를 벗어났습니다")
		}
		c.place = place{c.City, *c.Lat, *c.Lon, tz}
		return nil
	}
	p, ok := cities[c.City]
	if !ok {
		names := make([]string, 0, len(cities))
		for n := range cities {
			names = append(names, n)
		}
		sort.Strings(names)
		return fmt.Errorf("도시 %q가 목록에 없습니다. lat, lon을 함께 적거나 다음 중에서 고르세요: %s", c.City, strings.Join(names, ", "))
	}
	c.place = place{c.City, p[0], p[1], tz}
	return nil
}
