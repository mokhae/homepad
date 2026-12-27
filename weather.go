package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// 화면에 보내는 날씨. 값이 없는 항목은 null로 나가고 화면에서 "-"로 보인다.
type weather struct {
	PlaceID   string    `json:"placeId"`
	FetchedAt time.Time `json:"fetchedAt"`
	Demo      bool      `json:"demo,omitempty"`
	Temp      *float64  `json:"temp"`
	Feels     *float64  `json:"feels"`
	Humidity  *float64  `json:"humidity"`
	Wind      *float64  `json:"wind"` // m/s
	Code      *int      `json:"code"`
	IsDay     bool      `json:"isDay"`
	Yesterday *float64  `json:"yesterday"` // 어제 같은 시각 기온
	PM10      *float64  `json:"pm10"`
	PM25      *float64  `json:"pm25"`
	Hours     []hour    `json:"hours"`
	Days      []day     `json:"days"`
}

type hour struct {
	Time  string   `json:"time"` // 2026-12-27T09:00 (지역 현지 시각)
	Temp  *float64 `json:"temp"`
	Code  *int     `json:"code"`
	Rain  *float64 `json:"rain"` // 강수확률 %
	IsDay bool     `json:"isDay"`
}

type day struct {
	Date    string   `json:"date"`
	Code    *int     `json:"code"`
	High    *float64 `json:"high"`
	Low     *float64 `json:"low"`
	Rain    *float64 `json:"rain"`
	Sunrise string   `json:"sunrise"`
	Sunset  string   `json:"sunset"`
}

type weatherSource interface {
	fetch(ctx context.Context, p place) (*weather, error)
}

// weatherCache는 ttl 동안 같은 값을 돌려주고, 갱신에 실패하면 마지막 값을 유지한다.
type weatherCache struct {
	src        weatherSource
	place      place
	ttl, retry time.Duration
	now        func() time.Time

	mu   sync.Mutex
	last *weather
	next time.Time
}

func (c *weatherCache) get(ctx context.Context) (*weather, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now().Before(c.next) {
		return c.last, nil
	}
	w, err := c.src.fetch(ctx, c.place)
	if err != nil {
		c.next = c.now().Add(c.retry)
		return c.last, err
	}
	w.FetchedAt, w.PlaceID = c.now(), c.place.id()
	c.last, c.next = w, c.now().Add(c.ttl)
	return w, nil
}

type openMeteo struct {
	client           *http.Client
	forecastURL, air string
}

func newOpenMeteo() *openMeteo {
	return &openMeteo{
		client:      &http.Client{Timeout: 12 * time.Second},
		forecastURL: "https://api.open-meteo.com/v1/forecast",
		air:         "https://air-quality-api.open-meteo.com/v1/air-quality",
	}
}

type omForecast struct {
	Current struct {
		Time     string   `json:"time"`
		Temp     *float64 `json:"temperature_2m"`
		Feels    *float64 `json:"apparent_temperature"`
		Humidity *float64 `json:"relative_humidity_2m"`
		Wind     *float64 `json:"wind_speed_10m"`
		Code     *int     `json:"weather_code"`
		IsDay    int      `json:"is_day"`
	} `json:"current"`
	Hourly struct {
		Time  []string   `json:"time"`
		Temp  []*float64 `json:"temperature_2m"`
		Code  []*int     `json:"weather_code"`
		Rain  []*float64 `json:"precipitation_probability"`
		IsDay []*int     `json:"is_day"`
	} `json:"hourly"`
	Daily struct {
		Time    []string   `json:"time"`
		Code    []*int     `json:"weather_code"`
		High    []*float64 `json:"temperature_2m_max"`
		Low     []*float64 `json:"temperature_2m_min"`
		Rain    []*float64 `json:"precipitation_probability_max"`
		Sunrise []string   `json:"sunrise"`
		Sunset  []string   `json:"sunset"`
	} `json:"daily"`
}

func (o *openMeteo) fetch(ctx context.Context, p place) (*weather, error) {
	q := url.Values{
		"latitude":        {strconv.FormatFloat(p.Lat, 'f', 4, 64)},
		"longitude":       {strconv.FormatFloat(p.Lon, 'f', 4, 64)},
		"timezone":        {p.Timezone},
		"wind_speed_unit": {"ms"},
		"past_days":       {"1"},
		"forecast_days":   {"7"},
		"current":         {"temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,weather_code,is_day"},
		"hourly":          {"temperature_2m,weather_code,precipitation_probability,is_day"},
		"daily":           {"weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,sunrise,sunset"},
	}
	var f omForecast
	if err := o.getJSON(ctx, o.forecastURL+"?"+q.Encode(), &f); err != nil {
		return nil, err
	}
	w, err := convert(&f)
	if err != nil {
		return nil, err
	}

	// 미세먼지는 별도 서비스라, 실패해도 나머지 날씨는 보여 준다.
	aq := url.Values{"latitude": q["latitude"], "longitude": q["longitude"], "timezone": q["timezone"], "current": {"pm10,pm2_5"}}
	var a struct {
		Current struct {
			PM10 *float64 `json:"pm10"`
			PM25 *float64 `json:"pm2_5"`
		} `json:"current"`
	}
	if err := o.getJSON(ctx, o.air+"?"+aq.Encode(), &a); err == nil {
		w.PM10, w.PM25 = a.Current.PM10, a.Current.PM25
	}
	return w, nil
}

func (o *openMeteo) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ipad-dashboard/1.0")
	res, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s 응답 %s", req.URL.Host, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

func at[T any](s []T, i int) (v T) {
	if i >= 0 && i < len(s) {
		v = s[i]
	}
	return v
}

func convert(f *omForecast) (*weather, error) {
	c := f.Current
	if len(c.Time) < 13 {
		return nil, errors.New("날씨 응답에 현재 시각이 없습니다")
	}
	w := &weather{Temp: c.Temp, Feels: c.Feels, Humidity: c.Humidity, Wind: c.Wind, Code: c.Code, IsDay: c.IsDay == 1}

	h := f.Hourly
	start := -1
	for i, t := range h.Time {
		if t == c.Time[:13]+":00" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, errors.New("날씨 응답에 현재 시각의 예보가 없습니다")
	}
	w.Yesterday = at(h.Temp, start-24)
	for i := start; i < len(h.Time) && i <= start+24; i++ {
		isDay := at(h.IsDay, i)
		w.Hours = append(w.Hours, hour{h.Time[i], at(h.Temp, i), at(h.Code, i), at(h.Rain, i), isDay != nil && *isDay == 1})
	}

	d := f.Daily
	for i, t := range d.Time {
		if t >= c.Time[:10] {
			w.Days = append(w.Days, day{t, at(d.Code, i), at(d.High, i), at(d.Low, i), at(d.Rain, i), at(d.Sunrise, i), at(d.Sunset, i)})
		}
	}
	return w, nil
}

// demoSource는 인터넷 없이 화면을 볼 때 쓰는 예시 날씨다.
type demoSource struct{}

func (demoSource) fetch(_ context.Context, p place) (*weather, error) {
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(loc)
	num := func(v float64) *float64 { v = math.Round(v*10) / 10; return &v }
	code := func(v int) *int { return &v }
	temp := func(t time.Time) float64 {
		return -1 + 5*math.Sin((float64(t.Hour())-9)/24*2*math.Pi)
	}
	isDay := func(t time.Time) bool { return t.Hour() >= 8 && t.Hour() < 17 }

	w := &weather{Demo: true, Temp: num(temp(now)), Feels: num(temp(now) - 3), Humidity: num(48), Wind: num(2.6),
		Code: code(2), IsDay: isDay(now), Yesterday: num(temp(now) + 2), PM10: num(42), PM25: num(38)}
	start := now.Truncate(time.Hour)
	for i := 0; i <= 24; i++ {
		t := start.Add(time.Duration(i) * time.Hour)
		c, rain := 2, 5.0
		if i >= 9 && i <= 15 {
			c, rain = 73, 70-10*math.Abs(float64(i-12))
		}
		w.Hours = append(w.Hours, hour{t.Format("2006-01-02T15:04"), num(temp(t)), code(c), num(rain), isDay(t)})
	}
	codes := []int{2, 73, 3, 0, 1, 61, 45}
	for i, c := range codes {
		d := now.AddDate(0, 0, i).Format("2006-01-02")
		w.Days = append(w.Days, day{d, code(c), num(4 - float64(i%4)), num(-6 + float64(i%3)*2),
			num([]float64{10, 70, 20, 0, 0, 60, 10}[i]), d + "T07:46", d + "T17:20"})
	}
	return w, nil
}
