package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// dashboard는 지금 보여 주는 지역과 그 지역의 날씨 캐시를 들고 있다.
// 지역은 아이패드의 지도에서 바꿀 수 있고, 바꾸면 설정 파일에 저장한다.
type dashboard struct {
	cfgPath string
	src     weatherSource
	loc     locator

	mu    sync.Mutex
	cfg   config
	cache *weatherCache
}

func (d *dashboard) use(cfg config) {
	d.cfg = cfg
	d.cache = &weatherCache{src: d.src, place: cfg.place, ttl: 10 * time.Minute, retry: time.Minute, now: time.Now}
}

func (d *dashboard) current() (config, *weatherCache) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cfg, d.cache
}

// setPlace는 설정 파일을 다시 읽어 지역만 바꾸므로, 실행 중에 손으로 고친 다른 항목도 남는다.
func (d *dashboard) setPlace(p place) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	cfg, err := loadConfig(d.cfgPath)
	if err != nil {
		return err
	}
	cfg.City, cfg.Lat, cfg.Lon, cfg.Timezone = p.Name, &p.Lat, &p.Lon, p.Timezone
	if err := cfg.resolve(); err != nil {
		return err
	}
	if err := saveConfig(d.cfgPath, cfg); err != nil {
		return err
	}
	d.use(cfg)
	return nil
}

func saveConfig(path string, cfg config) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// located는 지도에서 누른 지점의 정보다.
type located struct {
	Name      string   `json:"name"`
	Region    string   `json:"region"`
	Lat       float64  `json:"lat"`
	Lon       float64  `json:"lon"`
	Timezone  string   `json:"timezone"`
	UTCOffset int      `json:"utcOffset"`
	Temp      *float64 `json:"temp"`
}

type locator interface {
	locate(ctx context.Context, lat, lon float64) (*located, error)
}

// onlineLocator는 시간대와 기온을 Open-Meteo에서, 지명을 OpenStreetMap에서 찾는다.
type onlineLocator struct {
	om         *openMeteo
	reverseURL string
}

func newOnlineLocator() *onlineLocator {
	return &onlineLocator{newOpenMeteo(), "https://nominatim.openstreetmap.org/reverse"}
}

func (o *onlineLocator) locate(ctx context.Context, lat, lon float64) (*located, error) {
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
	var w struct {
		Timezone string `json:"timezone"`
		Offset   int    `json:"utc_offset_seconds"`
		Current  struct {
			Temp *float64 `json:"temperature_2m"`
		} `json:"current"`
	}
	q := url.Values{"latitude": {f(lat)}, "longitude": {f(lon)}, "timezone": {"auto"}, "current": {"temperature_2m"}}
	if err := o.om.getJSON(ctx, o.om.forecastURL+"?"+q.Encode(), &w); err != nil {
		return nil, err
	}
	if w.Timezone == "" {
		return nil, errors.New("시간대를 찾지 못했습니다")
	}
	l := &located{Lat: lat, Lon: lon, Timezone: w.Timezone, UTCOffset: w.Offset, Temp: w.Current.Temp}

	// 바다처럼 지명이 없는 곳이거나 지명 서버가 응답하지 않으면 좌표를 이름으로 쓴다.
	var r struct {
		Address map[string]string `json:"address"`
	}
	q = url.Values{"lat": {f(lat)}, "lon": {f(lon)}, "format": {"jsonv2"}, "zoom": {"10"}, "accept-language": {"ko"}}
	if err := o.om.getJSON(ctx, o.reverseURL+"?"+q.Encode(), &r); err == nil {
		l.Name, l.Region = placeName(r.Address)
	}
	if l.Name == "" {
		l.Name = fmt.Sprintf("%.2f, %.2f", lat, lon)
	}
	return l, nil
}

func placeName(a map[string]string) (name, region string) {
	for _, k := range []string{"city", "town", "municipality", "county", "village", "province", "state", "country"} {
		if a[k] != "" {
			name = a[k]
			break
		}
	}
	var parts []string
	for _, k := range []string{"province", "state", "country"} {
		if v := a[k]; v != "" && v != name {
			parts = append(parts, v)
		}
	}
	return name, strings.Join(parts, ", ")
}

func (d *dashboard) handleLocate(w http.ResponseWriter, r *http.Request) {
	lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	if err1 != nil || err2 != nil || !validCoord(lat, lon) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "좌표가 올바르지 않습니다"})
		return
	}
	l, err := d.loc.locate(r.Context(), lat, lon)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "지역 정보를 가져오지 못했습니다"})
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (d *dashboard) handleSetPlace(w http.ResponseWriter, r *http.Request) {
	// JSON만 받으면 다른 웹사이트가 몰래 보내는 요청은 브라우저가 막아 준다.
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "잘못된 요청입니다"})
		return
	}
	var l located
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&l)
	l.Name = strings.TrimSpace(l.Name)
	if err != nil || l.Name == "" || utf8.RuneCountInString(l.Name) > 60 || l.Timezone == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "잘못된 요청입니다"})
		return
	}
	if err := d.setPlace(place{l.Name, l.Lat, l.Lon, l.Timezone}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
