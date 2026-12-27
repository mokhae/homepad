// 구형 아이패드(iPad Air 2, Safari 15)용 벽걸이 대시보드 서버.
// 화면 파일과 달력 데이터가 실행 파일 안에 들어 있어 exe 하나로 동작한다.
package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata" // Windows에는 시간대 DB가 없을 수 있어 함께 넣는다.
)

//go:embed web
var webFS embed.FS

//go:embed calendar_data.json
var calendarJSON []byte

type calendarData struct {
	Holidays map[string][]string  `json:"holidays"` // "2026-01-01" → 이름들
	Lunar    [][3]json.RawMessage `json:"lunar"`    // [음력 초하루의 양력 날짜, 음력 월, 윤달 여부]
}

func main() {
	demo := flag.Bool("demo", false, "인터넷 없이 예시 날씨로 화면을 확인")
	cfgPath := flag.String("config", defaultConfigPath(), "설정 파일 경로")
	flag.Parse()

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("설정 파일 오류 (%s): %v", *cfgPath, err)
	}

	var src weatherSource = newOpenMeteo()
	if *demo {
		src = demoSource{}
	}
	h, err := newHandler(*cfgPath, cfg, src, newOnlineLocator())
	if err != nil {
		log.Fatal(err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		log.Fatalf("%d번 포트를 열 수 없습니다. config.json의 port를 바꿔 주세요: %v", cfg.Port, err)
	}
	fmt.Printf("대시보드 실행 중 (지역: %s, 설정: %s)\n", cfg.place.Name, *cfgPath)
	fmt.Println("아이패드 사파리에서 아래 주소 중 하나를 여세요. 아이패드와 같은 공유기에 연결된 주소여야 합니다.")
	for _, ip := range lanIPs() {
		fmt.Printf("  http://%s:%d\n", ip, cfg.Port)
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.Serve(ln))
}

func defaultConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(exe), "config.json")
}

func newHandler(cfgPath string, cfg config, src weatherSource, loc locator) (http.Handler, error) {
	var cal calendarData
	if err := json.Unmarshal(calendarJSON, &cal); err != nil {
		return nil, fmt.Errorf("달력 데이터: %w", err)
	}
	for _, x := range cfg.ExtraHolidays {
		cal.Holidays[x.Date] = append(cal.Holidays[x.Date], x.Name)
	}
	static, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	version, err := assetVersion(static)
	if err != nil {
		return nil, err
	}
	d := &dashboard{cfgPath: cfgPath, src: src, loc: loc}
	d.use(cfg)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		// version이 바뀌면 화면이 스스로 새로고침한다.
		cfg, _ := d.current()
		p, offset := cfg.place, 9*3600
		if zone, err := time.LoadLocation(p.Timezone); err == nil {
			_, offset = time.Now().In(zone).Zone()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version": version, "clock24h": cfg.Clock24h, "place": p.Name, "placeId": p.id(),
			"lat": p.Lat, "lon": p.Lon, "utcOffset": offset,
		})
	})
	mux.HandleFunc("/api/calendar", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, cal)
	})
	mux.HandleFunc("/api/weather", func(w http.ResponseWriter, r *http.Request) {
		_, cache := d.current()
		data, err := cache.get(r.Context())
		if err != nil {
			log.Printf("날씨 갱신 실패: %v", err)
		}
		if data == nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "날씨를 가져오지 못했습니다"})
			return
		}
		writeJSON(w, http.StatusOK, data)
	})
	mux.HandleFunc("/api/locate", d.handleLocate)
	mux.HandleFunc("/api/place", d.handleSetPlace)
	files := http.FileServer(http.FS(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	return mux, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func assetVersion(static fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(static, p)
		h.Write(b)
		return err
	})
	return hex.EncodeToString(h.Sum(nil))[:12], err
}

func lanIPs() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			out = append(out, n.IP.String())
		}
	}
	if len(out) == 0 {
		out = []string{"localhost"}
	}
	return out
}
