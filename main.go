package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
	_ "time/tzdata"
)

//go:embed web/* words.json pronunciation.json
var assets embed.FS

type Phonetics struct {
	US string `json:"us"`
	UK string `json:"uk"`
}

type Word struct {
	IPA     Phonetics `json:"ipa"`
	Term    string    `json:"term"`
	Pos     string    `json:"pos"`
	Meaning string    `json:"meaning"`
	Page    int       `json:"page"`
}

type Card struct {
	// nil distinguishes old records without a self-assessment from "不认识" (0).
	Rating     *int   `json:"rating,omitempty"`
	PlanDate   string `json:"planDate,omitempty"`
	Sequential bool   `json:"sequential,omitempty"`
	Mastered   string `json:"mastered,omitempty"`
	Star       bool   `json:"star,omitempty"`
	Wrong      bool   `json:"wrong,omitempty"`
	Level      int    `json:"level,omitempty"`
	Due        string `json:"due,omitempty"`
	Last       string `json:"last,omitempty"`
}
type Day struct {
	SequenceNew int `json:"sequenceNew"`
	New         int `json:"new"`
	Review      int `json:"review"`
	Quiz        int `json:"quiz"`
	Correct     int `json:"correct"`
}
type State struct {
	BookNext      [4]int `json:"bookNext"`
	SequenceStart *int   `json:"sequenceStart,omitempty"`
	PlanEnabled   bool   `json:"planEnabled"`
	// Zero-based position. Before the first sequential session, follow the first unseen word.
	Cursor   int            `json:"cursor"`
	Revision int            `json:"revision"`
	Goal     int            `json:"goal"`
	Cards    map[int]Card   `json:"cards"`
	Days     map[string]Day `json:"days"`
}
type View struct {
	State
	Practice []int  `json:"practice"`
	Today    string `json:"today"`
	Fresh    []int  `json:"fresh"`
	Review   []int  `json:"review"`
	Studied  int    `json:"studied"`
}
type Action struct {
	Book        *int   `json:"book,omitempty"`
	PlanEnabled *bool  `json:"planEnabled,omitempty"`
	Revision    int    `json:"revision"`
	Type        string `json:"type"`
	ID          int    `json:"id"`
	Value       int    `json:"value"`
}
type Server struct {
	sync.Mutex
	state State
	path  string
	words []Word
	zone  *time.Location
}

func openServer(dir string) (*Server, error) {
	s := &Server{path: filepath.Join(dir, "progress.json"), state: State{PlanEnabled: true, Cursor: -1, Goal: 20, Cards: map[int]Card{}, Days: map[string]Day{}}}
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, err
	}
	s.zone = zone
	book, err := assets.ReadFile("words.json")
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(book, &s.words); err != nil {
		return nil, err
	}
	if len(s.words) != 1000 {
		return nil, errors.New("expected 1000 words")
	}
	raw, err := assets.ReadFile("pronunciation.json")
	if err != nil {
		return nil, err
	}
	var phonetics map[string]Phonetics
	if err = json.Unmarshal(raw, &phonetics); err != nil {
		return nil, err
	}
	for i, w := range s.words {
		ipa := phonetics[w.Term]
		if ipa.US == "" || ipa.UK == "" {
			return nil, errors.New("missing IPA: " + w.Term)
		}
		s.words[i].IPA = ipa
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, s.save()
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &s.state); err != nil {
		return nil, err
	}
	if s.state.Cards == nil || s.state.Days == nil || s.state.Goal < 1 || s.state.Goal > 200 || s.state.Cursor < -1 || s.state.Cursor > len(s.words) {
		return nil, errors.New("invalid progress file")
	}
	if start := s.state.SequenceStart; start != nil && (*start < 0 || *start > s.state.Cursor || *start >= len(s.words)) {
		return nil, errors.New("invalid sequence start")
	}
	for id, c := range s.state.Cards {
		if c.Rating != nil {
			continue
		}
		// Legacy files recorded mastery explicitly. Quiz mistakes and review
		// intervals cannot reliably identify the other three ratings.
		if c.Mastered != "" {
			mastered := 3
			c.Rating = &mastered
		}
		if c.PlanDate == "" && !c.Sequential {
			c.PlanDate = c.Last
		}
		s.state.Cards[id] = c
	}
	return s, nil
}

func (s *Server) save() error {
	f, err := os.CreateTemp(filepath.Dir(s.path), ".progress-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s.state)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path)
}

func (s *Server) sequencePosition() int {
	if s.state.Cursor >= 0 {
		return s.state.Cursor
	}
	for i := range s.words {
		if s.state.Cards[i].Last == "" {
			return i
		}
	}
	return 0
}

func (s *Server) view(now time.Time) View {
	day := now.Format(time.DateOnly)
	v := View{State: s.state, Today: day, Fresh: []int{}, Review: []int{}, Practice: []int{}}
	v.Cursor = s.sequencePosition()
	left := v.Goal - v.Days[day].New + v.Days[day].SequenceNew
	for i := range s.words {
		c := v.Cards[i]
		if v.PlanEnabled && c.PlanDate == day {
			v.Practice = append(v.Practice, i)
		}
		if c.Last == "" {
			if v.PlanEnabled && len(v.Fresh) < left {
				v.Fresh = append(v.Fresh, i)
			}
			continue
		}
		// Any self-assessment counts once, independently of mastery and review dates.
		v.Studied++
		if v.PlanEnabled && c.Mastered == "" && c.Due <= day {
			v.Review = append(v.Review, i)
		}
	}
	sort.SliceStable(v.Review, func(i, j int) bool { return v.Cards[v.Review[i]].Due < v.Cards[v.Review[j]].Due })
	if v.PlanEnabled {
		v.Practice = append(v.Practice, v.Review...)
		v.Practice = append(v.Practice, v.Fresh...)
	} else {
		start, end := v.Cursor, v.Cursor
		if v.SequenceStart != nil {
			start = *v.SequenceStart
		} else if v.Cursor == len(s.words) {
			start = max(0, end-10)
		}
		if start == end {
			end = min(len(s.words), start+10)
		}
		for i := start; i < end; i++ {
			v.Practice = append(v.Practice, i)
		}
	}
	return v
}

var intervals = []int{1, 2, 4, 7, 15, 30, 60}
var invalid = errors.New("操作无效，请刷新后重试")

// apply runs with the lock held. A failed write also rolls back in-memory progress.
func (s *Server) apply(a Action, now time.Time) error {
	if a.ID < 0 || a.ID >= len(s.words) {
		return invalid
	}
	st := &s.state
	day := now.Format(time.DateOnly)
	c, hadCard := st.Cards[a.ID]
	d, hadDay := st.Days[day]
	oldCard, oldDay, oldState := c, d, *st
	switch a.Type {
	case "goal":
		if a.Value < 1 || a.Value > 200 {
			return invalid
		}
		st.Goal = a.Value
		if a.PlanEnabled != nil {
			st.PlanEnabled = *a.PlanEnabled
		}
	case "seek":
		st.SequenceStart = &a.ID
		st.Cursor = a.ID
	case "star":
		c.Star = !c.Star
	case "quiz":
		if a.Value != 0 && a.Value != 1 {
			return invalid
		}
		d.Quiz++
		d.Correct += a.Value
		c.Wrong = a.Value == 0
	case "grade", "sequence", "book":
		ordered := a.Type == "sequence"
		fromBook := a.Type == "book"
		if a.Value < 0 || a.Value > 3 {
			return invalid
		}
		if fromBook {
			if c.Last == "" || a.Book == nil {
				return invalid
			}
			source := -1 // Previously studied, with no recorded rating.
			if c.Rating != nil {
				source = *c.Rating
			}
			if source != *a.Book || source < -1 || source >= len(st.BookNext) {
				return invalid
			}
			if source >= 0 {
				st.BookNext[source] = 0
				for i := a.ID + 1; i < len(s.words); i++ {
					if next := st.Cards[i].Rating; next != nil && *next == source {
						st.BookNext[source] = i
						break
					}
				}
			}
		} else if ordered {
			if a.ID != s.sequencePosition() {
				return invalid
			}
			if st.SequenceStart == nil {
				st.SequenceStart = &a.ID
			}
			st.Cursor = a.ID + 1
		} else if !st.PlanEnabled || c.Mastered != "" || (c.Last != "" && c.Due > day) {
			return invalid
		}
		if c.Last == "" {
			if ordered {
				d.SequenceNew++
			} else if d.New-d.SequenceNew >= st.Goal {
				return invalid
			}
			d.New++
		} else {
			d.Review++
		}
		switch a.Value {
		case 0:
			c.Level = 0
			c.Wrong = true
		case 1:
			c.Level = max(0, c.Level-1)
		case 2:
			if c.Last != "" && c.Last != day {
				c.Level = min(len(intervals)-1, c.Level+1)
			}
		}
		if a.Type == "grade" {
			c.PlanDate = day
		}
		c.Rating = &a.Value
		c.Sequential = ordered
		c.Last = day
		if a.Value == 3 {
			if c.Mastered == "" {
				c.Mastered = day
			}
			c.Due, c.Level, c.Wrong = "", 0, false
		} else {
			c.Mastered = ""
			c.Due = now.AddDate(0, 0, intervals[c.Level]).Format(time.DateOnly)
		}
	default:
		return invalid
	}
	if a.Type != "goal" && a.Type != "seek" {
		st.Cards[a.ID] = c
	}
	if a.Type == "quiz" || a.Type == "grade" || a.Type == "sequence" || a.Type == "book" {
		st.Days[day] = d
	}
	st.Revision++
	if err := s.save(); err != nil {
		*st = oldState
		if hadCard {
			st.Cards[a.ID] = oldCard
		} else {
			delete(st.Cards, a.ID)
		}
		if hadDay {
			st.Days[day] = oldDay
		} else {
			delete(st.Days, day)
		}
		return err
	}
	return nil
}

func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	var a Action
	if r.Method == "POST" {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "需要 JSON", 415)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		dec.DisallowUnknownFields()
		if dec.Decode(&a) != nil || dec.Decode(&struct{}{}) != io.EOF {
			http.Error(w, "请求格式有误", 400)
			return
		}
	}
	s.Lock()
	defer s.Unlock()
	now := time.Now().In(s.zone)
	status := 200
	if r.Method == "POST" {
		if a.Revision != s.state.Revision {
			status = 409
		} else if err := s.apply(a, now); err != nil {
			if errors.Is(err, invalid) {
				http.Error(w, err.Error(), 400)
				return
			}
			log.Print(err)
			http.Error(w, "进度保存失败，请检查数据目录", 500)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(s.view(now))
}

func (s *Server) handler(password string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/words", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.words)
	})
	m.HandleFunc("GET /api/progress", s.progress)
	m.HandleFunc("POST /api/progress", s.progress)
	web, _ := fs.Sub(assets, "web")
	m.Handle("GET /", http.FileServerFS(web))
	expected := sha256.Sum256([]byte(password))
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		w.Header().Set("Cache-Control", "no-store")
		if password == "" && r.Host != "localhost" && r.Host != "127.0.0.1" && r.Host != "[::1]" {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
				http.Error(w, "本机访问请使用 localhost 或回环地址", http.StatusForbidden)
				return
			}
		}
		if password != "" {
			user, pass, ok := r.BasicAuth()
			hash := sha256.Sum256([]byte(pass))
			if !ok || user != "study" || subtle.ConstantTimeCompare(hash[:], expected[:]) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Ciyu", charset="UTF-8"`)
				http.Error(w, "请登录", 401)
				return
			}
		}
		m.ServeHTTP(w, r)
	}))
}
func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	password := os.Getenv("APP_PASSWORD")
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		log.Fatal(err)
	}
	if !net.ParseIP(host).IsLoopback() && len(password) < 12 {
		log.Fatal("非回环地址监听必须设置至少 12 字节的 APP_PASSWORD")
	}
	s, err := openServer(dir)
	if err != nil {
		log.Fatal(err)
	}
	srv := http.Server{Addr: addr, Handler: s.handler(password), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("词屿 http://%s", addr)
	log.Fatal(srv.ListenAndServe())
}
