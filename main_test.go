package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestVocabulary(t *testing.T) {
	s, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, w := range s.words {
		k := strings.ToLower(w.Term)
		if seen[k] || w.Page != 2+i/40 || k == "" || w.Pos == "" || !strings.ContainsFunc(w.Meaning, func(r rune) bool { return unicode.Is(unicode.Han, r) }) || strings.Contains(w.Meaning, "\n") {
			t.Fatalf("row %d: %+v", i, w)
		}
		seen[k] = true
	}
	if s.words[0].Term != "according to" || s.words[999].Term != "grave" {
		t.Fatal("order")
	}
}

func TestPlanAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, s.zone)
	if len(s.view(now).Fresh) != 20 {
		t.Fatal("default goal")
	}
	for _, a := range []Action{{Type: "goal", Value: 2}, {Type: "star", ID: 1}, {Type: "grade", Value: 2}, {Type: "grade", ID: 1}, {Type: "quiz", ID: 3}} {
		if err := s.apply(a, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.apply(Action{Type: "grade", ID: 2}, now); err == nil {
		t.Fatal("quota")
	}
	if err := s.apply(Action{Type: "grade"}, now); err == nil {
		t.Fatal("duplicate")
	}
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := s.view(now)
	if v.Studied != 2 || len(v.Fresh) != 0 || !v.Cards[1].Star || !v.Cards[1].Wrong || !v.Cards[3].Wrong || v.Days[v.Today].Quiz != 1 || v.Revision != 5 {
		t.Fatal("restore")
	}
	now = now.Add(2 * time.Minute)
	v = s.view(now)
	if len(v.Review) != 2 || len(v.Fresh) != 2 || v.Fresh[0] != 2 {
		t.Fatal("new day")
	}
	if err := s.apply(Action{Type: "grade", Value: 2}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.apply(Action{Type: "quiz", ID: 1, Value: 1}, now); err != nil {
		t.Fatal(err)
	}
	v = s.view(now)
	if v.Cards[0].Due != "2027-01-03" || v.Cards[1].Wrong || v.Days[v.Today].Review != 1 || v.Days[v.Today].Correct != 1 {
		t.Fatal("interval or quiz")
	}
	s.path = dir + "/missing/file"
	if s.apply(Action{Type: "star", ID: 1}, now) == nil || !s.state.Cards[1].Star || s.state.Revision != 7 {
		t.Fatal("rollback")
	}
}

func loginCookie(t *testing.T, s *Server, username, password string) string {
	t.Helper()
	body := `{"username":"` + username + `","password":"` + password + `"}`
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("login: got %d, body %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == authCookieName {
			return c.String()
		}
	}
	t.Fatal("login did not set session cookie")
	return ""
}

func TestHTTP(t *testing.T) {
	s, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := newAuthConfig("tester", "testing-only-12")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAuthConfig(s.authPath, cfg); err != nil {
		t.Fatal(err)
	}
	handler := s.handler()
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/", 302}, {"/api/words", 401}, {"/login", 200},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != tc.want {
			t.Errorf("unauthenticated %s: got %d, want %d", tc.path, rec.Code, tc.want)
		}
		if tc.path == "/" && !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
			t.Errorf("unauthenticated redirect: %q", rec.Header().Get("Location"))
		}
	}
	// 错误密码不发 Cookie；正确密码得到 HttpOnly 会话 Cookie。
	wrong := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"tester","password":"wrong-password"}`))
	wrong.Header.Set("Content-Type", "application/json")
	wrongRec := httptest.NewRecorder()
	handler.ServeHTTP(wrongRec, wrong)
	if wrongRec.Code != 401 || strings.Contains(wrongRec.Header().Get("Set-Cookie"), authCookieName) {
		t.Fatalf("wrong login: got %d, set-cookie %q", wrongRec.Code, wrongRec.Header().Get("Set-Cookie"))
	}
	cookie := loginCookie(t, s, "tester", "testing-only-12")
	if !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Lax") {
		t.Fatalf("session cookie attributes: %s", cookie)
	}
	for _, tc := range []struct {
		path, body, origin string
		want               int
	}{
		{"/", "", "", 200}, {"/api/words", "", "", 200},
		{"/progress.json", "", "", 404}, {"/api/progress", `{"type":"grade","id":1000}`, "", 400},
		{"/api/progress", `{"type":"goal","value":0}`, "", 400},
		{"/api/progress", `{"type":"star"}`, "https://other.example", 403},
		{"/api/progress", `{"type":"star"}`, "", 200},
		{"/api/progress", `{"type":"grade","revision":0}`, "", 409},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", cookie)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != tc.want {
			t.Errorf("%s %s: got %d, want %d", tc.path, tc.body, rec.Code, tc.want)
		}
	}
}

func TestAuthCommandsAndSessions(t *testing.T) {
	dir := t.TempDir()
	var out strings.Builder
	if err := runSetAuth(nil, dir, strings.NewReader("alice\ncorrect horse battery\ncorrect horse battery\n"), &out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "auth.json")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("auth file permission: %v %v", info, err)
	}
	cfg, exists, err := loadAuthConfig(path)
	if err != nil || !exists || cfg.Username != "alice" || !cfg.verify("alice", "correct horse battery") || cfg.verify("alice", "wrong-password") || cfg.verify("bob", "correct horse battery") {
		t.Fatal("set-auth")
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	token, _, err := cfg.sessionToken(now)
	if err != nil || !cfg.validSession(token, now) || cfg.validSession(token+"x", now) || cfg.validSession(token, now.Add(8*24*time.Hour)) {
		t.Fatal("session token")
	}
	if err := runSetPassword(nil, dir, strings.NewReader("new correct horse\nnew correct horse\n"), &out); err != nil {
		t.Fatal(err)
	}
	cfg, _, _ = loadAuthConfig(path)
	if cfg.Username != "alice" || cfg.verify("alice", "correct horse battery") || !cfg.verify("alice", "new correct horse") || cfg.validSession(token, now) {
		t.Fatal("set-password did not rotate credentials")
	}
	if err := runSetUsername([]string{"-username", "bob"}, dir, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	cfg, _, _ = loadAuthConfig(path)
	if cfg.Username != "bob" || !cfg.verify("bob", "new correct horse") || cfg.verify("alice", "new correct horse") {
		t.Fatal("set-username")
	}
	shortDir := t.TempDir()
	if err := runSetAuth(nil, shortDir, strings.NewReader("alice\nshort\nshort\n"), &out); err == nil {
		t.Fatal("short password accepted")
	}
	if _, err := os.Stat(filepath.Join(shortDir, "auth.json")); !os.IsNotExist(err) {
		t.Fatalf("short password created auth file: %v", err)
	}
	for in, want := range map[string]string{
		"":                     "/",
		"/#study":              "/#study",
		"/books/1?x=1":         "/books/1?x=1",
		"//evil.example":       "/",
		"https://evil.example": "/",
		"/login":               "/",
	} {
		if got := sanitizeNext(in); got != want {
			t.Errorf("sanitizeNext(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestLoginThrottleAndLoopbackDev(t *testing.T) {
	s, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := newAuthConfig("tester", "testing-only-12")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAuthConfig(s.authPath, cfg); err != nil {
		t.Fatal(err)
	}
	handler := s.handler()
	login := func(password string) int {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"tester","password":"`+password+`"}`))
		r.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec.Code
	}
	for i := 0; i < 4; i++ {
		if code := login("wrong-password"); code != 401 {
			t.Fatalf("wrong login %d: got %d", i, code)
		}
	}
	if code := login("wrong-password"); code != 429 {
		t.Fatalf("fifth wrong login: got %d, want 429", code)
	}
	if code := login("testing-only-12"); code != 429 {
		t.Fatalf("locked correct login: got %d, want 429", code)
	}

	dev, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	devHandler := dev.handler()
	local := httptest.NewRequest("GET", "/", nil)
	local.RemoteAddr = "127.0.0.1:1234"
	local.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	devHandler.ServeHTTP(rec, local)
	if rec.Code != 200 {
		t.Fatalf("loopback dev: got %d", rec.Code)
	}
	for path, want := range map[string]int{"/": 503, "/api/words": 503, "/login": 200} {
		r := httptest.NewRequest("GET", path, nil)
		rec := httptest.NewRecorder()
		devHandler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("unconfigured remote %s: got %d, want %d", path, rec.Code, want)
		}
	}
}

func TestSequenceAndMastery(t *testing.T) {
	dir := t.TempDir()
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, s.zone)
	apply := func(a Action) {
		t.Helper()
		if err := s.apply(a, now); err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
	}
	plan := func(on bool) { apply(Action{Type: "goal", Value: 1, PlanEnabled: &on}) }
	plan(true)
	apply(Action{Type: "grade", ID: 0, Value: 2})
	if v := s.view(now); v.Studied != 1 || v.Cards[0].Mastered != "" || len(v.Fresh) != 0 || v.Cursor != 1 {
		t.Fatal("recognition is not mastery")
	}
	plan(false)
	if s.apply(Action{Type: "grade", ID: 0}, now.AddDate(0, 0, 1)) == nil {
		t.Fatal("plan is disabled")
	}
	apply(Action{Type: "seek", ID: 995})
	if s.apply(Action{Type: "sequence", ID: 0}, now) == nil {
		t.Fatal("stale position")
	}
	for i := range 4 {
		apply(Action{Type: "sequence", ID: 995 + i, Value: i})
	}
	apply(Action{Type: "quiz", ID: 995, Value: 1})
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	v := s.view(now)
	if v.Cursor != 999 || v.PlanEnabled || len(v.Fresh) != 0 || len(v.Review) != 0 || v.Studied != 5 || v.Cards[998].Due != "" {
		t.Fatal("sequence restore or mastery")
	}
	apply(Action{Type: "sequence", ID: 999, Value: 3})
	plan(true)
	v = s.view(now)
	if v.Cursor != 1000 || v.Studied != 6 || len(v.Fresh) != 1 || len(v.Review) != 4 {
		t.Fatal("last word or resume plan")
	}
	apply(Action{Type: "grade", ID: 0, Value: 3})
	if s.view(now).Studied != 6 || s.state.Cards[0].Mastered == "" || s.view(now).Cursor != 1000 {
		t.Fatal("plan mastery or cursor")
	}
	apply(Action{Type: "seek", ID: 0})
	apply(Action{Type: "sequence", ID: 0, Value: 3})
	if s.view(now).Studied != 6 || s.state.Cards[0].Mastered == "" {
		t.Fatal("duplicate mastery")
	}
	apply(Action{Type: "seek", ID: 0})
	apply(Action{Type: "sequence", ID: 0, Value: 1})
	if s.view(now).Studied != 6 || s.state.Cards[0].Due == "" {
		t.Fatal("reassessment")
	}
	s.path = dir + "/missing/progress.json"
	if s.apply(Action{Type: "sequence", ID: 1, Value: 3}, now) == nil || s.state.Cursor != 1 || s.view(now).Studied != 6 {
		t.Fatal("cursor rollback")
	}
}

func TestOldProgress(t *testing.T) {
	dir := t.TempDir()
	old := `{"goal":100,"revision":31,"cards":{"0":{"last":"2026-12-12","due":"2026-12-13","star":true}},"days":{"2026-12-12":{"new":1,"quiz":10,"correct":10}}}`
	if err := os.WriteFile(filepath.Join(dir, "progress.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := s.view(time.Date(2026, 12, 12, 12, 0, 0, 0, s.zone))
	if !v.PlanEnabled || v.Goal != 100 || v.Cursor != 1 || v.Studied != 1 || len(v.Fresh) != 99 || !v.Cards[0].Star || v.Days[v.Today].Correct != 10 {
		t.Fatal("old records changed")
	}
}

func TestPracticeFollowsPrimaryMode(t *testing.T) {
	dir := t.TempDir()
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, s.zone)
	apply := func(a Action) {
		t.Helper()
		if err := s.apply(a, now); err != nil {
			t.Fatal(a, err)
		}
	}
	plan := func(on bool) { apply(Action{Type: "goal", Value: 3, PlanEnabled: &on}) }
	check := func(want ...int) {
		t.Helper()
		if got := s.view(now).Practice; !slices.Equal(got, want) {
			t.Fatalf("got %v; expected %v", got, want)
		}
	}
	checkRange := func(lo, hi int) {
		t.Helper()
		want := []int{}
		for i := lo; i <= hi; i++ {
			want = append(want, i)
		}
		check(want...)
	}
	plan(true)
	check(0, 1, 2)
	apply(Action{Type: "grade", ID: 0, Value: 3})
	apply(Action{Type: "grade", ID: 1, Value: 0})
	check(0, 1, 2)
	apply(Action{Type: "seek", ID: 10})
	apply(Action{Type: "sequence", ID: 10, Value: 0})
	// 当天顺序学过的词当天计入计划练习池。
	check(0, 1, 10, 2)
	plan(false)
	// 顺序池为最近段加向后预览（默认段30、每轮10），不再只到当前已学词。
	checkRange(10, 20)
	apply(Action{Type: "sequence", ID: 11, Value: 3})
	apply(Action{Type: "quiz", ID: 11, Value: 1})
	checkRange(10, 21)
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkRange(10, 21)
	apply(Action{Type: "seek", ID: 998})
	check(998, 999)
	apply(Action{Type: "sequence", ID: 998, Value: 1})
	check(998, 999)
	apply(Action{Type: "sequence", ID: 999, Value: 3})
	check(998, 999)
	plan(true)
	check(0, 1, 10, 11, 998, 999, 2)
	now = now.AddDate(0, 0, 1)
	check(1, 10, 998, 2, 3, 4)
	apply(Action{Type: "grade", ID: 1, Value: 3})
	check(1, 10, 998, 2, 3, 4)
}

func TestPracticeSettingsAndManualRange(t *testing.T) {
	dir := t.TempDir()
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, s.zone)
	apply := func(a Action) {
		t.Helper()
		if err := s.apply(a, now); err != nil {
			t.Fatal(a, err)
		}
	}
	ip := func(n int) *int { return &n }
	rng := func(lo, hi int) []int {
		out := []int{}
		for i := lo; i <= hi; i++ {
			out = append(out, i)
		}
		return out
	}
	if v := s.view(now); v.PracticePerRound != 10 || v.PracticeWindow != 30 || v.PracticeRange != nil {
		t.Fatal("practice defaults")
	}
	for _, a := range []Action{
		{Type: "goal", Value: 20, PerRound: ip(0)},
		{Type: "goal", Value: 20, PerRound: ip(101)},
		{Type: "goal", Value: 20, Window: ip(9)},
		{Type: "goal", Value: 20, Window: ip(201)},
	} {
		if s.apply(a, now) == nil || s.state.PracticePerRound != 10 || s.state.PracticeWindow != 30 {
			t.Fatal("invalid practice settings accepted", a)
		}
	}
	apply(Action{Type: "goal", Value: 20, PerRound: ip(5), Window: ip(20)})
	off := false
	apply(Action{Type: "goal", Value: 20, PlanEnabled: &off})
	if s.state.PracticePerRound != 5 || s.state.PracticeWindow != 20 {
		t.Fatal("practice settings not saved")
	}
	apply(Action{Type: "seek", ID: 0})
	for i := 0; i < 35; i++ {
		apply(Action{Type: "sequence", ID: i, Value: 2})
	}
	if got := s.view(now).Practice; !slices.Equal(got, rng(15, 44)) {
		t.Fatalf("sequence window: got %v; expected %v", got, rng(15, 44))
	}
	apply(Action{Type: "practiceRange", ID: 100, Value: 109})
	if got := s.view(now).Practice; !slices.Equal(got, rng(100, 109)) {
		t.Fatalf("manual range: got %v", got)
	}
	for _, a := range []Action{
		{Type: "practiceRange", ID: 110, Value: 109},
		{Type: "practiceRange", ID: 100, Value: 1000},
	} {
		if s.apply(a, now) == nil || s.state.PracticeRange.Start != 100 || s.state.PracticeRange.End != 109 {
			t.Fatal("invalid manual range accepted", a)
		}
	}
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.view(now); v.PracticePerRound != 5 || v.PracticeWindow != 20 || v.PracticeRange == nil || v.PracticeRange.Start != 100 || v.PracticeRange.End != 109 || !slices.Equal(v.Practice, rng(100, 109)) {
		t.Fatal("manual range restore")
	}
	apply(Action{Type: "clearPracticeRange"})
	if got := s.view(now).Practice; !slices.Equal(got, rng(15, 44)) {
		t.Fatalf("clear range: got %v", got)
	}
	apply(Action{Type: "range", ID: 500, Value: 2})
	apply(Action{Type: "range", ID: 501, Value: 3})
	apply(Action{Type: "range", ID: 501, Value: 0})
	v := s.view(now)
	if v.Cursor != 35 || *s.state.SequenceStart != 0 || v.Studied != 37 || v.Cards[500].Rating == nil || *v.Cards[500].Rating != 2 || v.Cards[500].Due != "2026-12-13" || v.Cards[500].Sequential || v.Cards[501].Mastered != "" || !v.Cards[501].Wrong || v.Days[v.Today].New != 37 || v.Days[v.Today].SequenceNew != 37 || v.Days[v.Today].Review != 1 {
		t.Fatal("range grading", v.Cards[500], v.Cards[501], v.Days[v.Today])
	}
	on := true
	apply(Action{Type: "goal", Value: 1, PlanEnabled: &on})
	if v = s.view(now); !slices.Equal(v.Fresh, []int{35}) || s.state.PracticePerRound != 5 || s.state.PracticeWindow != 20 {
		t.Fatal("range grading consumed plan quota", v.Fresh)
	}
	// 旧进度缺少新字段时补默认值。
	oldDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(oldDir, "progress.json"), []byte(`{"goal":20,"cards":{},"days":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := openServer(oldDir)
	if err != nil {
		t.Fatal(err)
	}
	if old.state.PracticePerRound != 10 || old.state.PracticeWindow != 30 || old.state.PracticeRange != nil || old.state.SequenceRange != nil {
		t.Fatal("legacy practice defaults")
	}
}

func TestSequenceRangeSeparateFromPracticeRange(t *testing.T) {
	dir := t.TempDir()
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, s.zone)
	apply := func(a Action) {
		t.Helper()
		if err := s.apply(a, now); err != nil {
			t.Fatal(a, err)
		}
	}
	rng := func(lo, hi int) []int {
		out := []int{}
		for i := lo; i <= hi; i++ {
			out = append(out, i)
		}
		return out
	}
	apply(Action{Type: "practiceRange", ID: 100, Value: 109})
	apply(Action{Type: "sequenceRange", ID: 200, Value: 219})
	v := s.view(now)
	if v.PracticeRange == nil || v.PracticeRange.Start != 100 || v.PracticeRange.End != 109 || v.SequenceRange == nil || v.SequenceRange.Start != 200 || v.SequenceRange.End != 219 || !slices.Equal(v.Practice, rng(100, 109)) || v.Cursor != 0 {
		t.Fatal("ranges not separate", v.PracticeRange, v.SequenceRange, v.Practice)
	}
	for _, a := range []Action{
		{Type: "sequenceRange", ID: 220, Value: 219},
		{Type: "sequenceRange", ID: 200, Value: 1000},
		{Type: "practiceRange", ID: 109, Value: 100},
	} {
		if s.apply(a, now) == nil || s.state.SequenceRange.Start != 200 || s.state.SequenceRange.End != 219 || s.state.PracticeRange.Start != 100 || s.state.PracticeRange.End != 109 {
			t.Fatal("invalid range accepted", a)
		}
	}
	// 清除专项练习范围不影响顺序打乱范围，反之亦然。
	apply(Action{Type: "clearPracticeRange"})
	v = s.view(now)
	if v.PracticeRange != nil || v.SequenceRange == nil || !slices.Equal(v.Practice, rng(0, 19)) {
		t.Fatal("clear practice range affected sequence range", v.Practice)
	}
	apply(Action{Type: "range", ID: 205, Value: 2})
	v = s.view(now)
	if v.Cursor != 0 || v.Studied != 1 || v.SequenceRange == nil || v.SequenceRange.Start != 200 {
		t.Fatal("sequence range grading moved sequence position")
	}
	apply(Action{Type: "clearSequenceRange"})
	if v = s.view(now); v.SequenceRange != nil || v.PracticeRange != nil {
		t.Fatal("clear sequence range")
	}
	apply(Action{Type: "practiceRange", ID: 100, Value: 109})
	apply(Action{Type: "sequenceRange", ID: 200, Value: 219})
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v = s.view(now); v.PracticeRange.Start != 100 || v.PracticeRange.End != 109 || v.SequenceRange.Start != 200 || v.SequenceRange.End != 219 || !slices.Equal(v.Practice, rng(100, 109)) {
		t.Fatal("separate ranges restore")
	}
}

func TestPronunciations(t *testing.T) {
	s, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range s.words {
		if w.IPA.US == "" || w.IPA.UK == "" {
			t.Fatal(w.Term)
		}
		for _, key := range []string{"us", "uk"} {
			name := "web/audio/" + key + "/" + strconv.Itoa(i+1) + ".mp3"
			data, err := assets.ReadFile(name)
			if err != nil || len(data) < 1500 || data[0] != 0xff || data[1]&0xe0 != 0xe0 {
				t.Errorf("bad audio %s", name)
			}
		}
	}
	cfg, err := newAuthConfig("tester", "demo-password-12")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAuthConfig(s.authPath, cfg); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/audio/uk/21.mp3", nil)
	r.Header.Set("Cookie", loginCookie(t, s, "tester", "demo-password-12"))
	r.Header.Set("Range", "bytes=0-63")
	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, r)
	if rec.Code != 206 || rec.Body.Len() != 64 || rec.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatal(rec.Code, rec.Header())
	}
}

func TestRatingBooks(t *testing.T) {
	dir := t.TempDir()
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, s.zone)
	apply := func(a Action) {
		t.Helper()
		if err := s.apply(a, now); err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
	}
	for i := range 5 {
		apply(Action{Type: "grade", ID: i, Value: i % 4})
	}
	apply(Action{Type: "seek", ID: 55})
	apply(Action{Type: "sequence", ID: 55, Value: 1})
	apply(Action{Type: "star", ID: 0})
	apply(Action{Type: "quiz", ID: 0, Value: 1})
	apply(Action{Type: "quiz", ID: 4, Value: 0})
	apply(Action{Type: "quiz", ID: 30, Value: 0})
	before := s.view(now)
	zero, one, three := 0, 1, 3
	for _, a := range []Action{
		{Type: "book", ID: 0, Value: 1},
		{Type: "book", ID: 0, Book: &one, Value: 2},
		{Type: "book", ID: 0, Book: &zero, Value: 4},
		{Type: "book", ID: 30, Book: &zero, Value: 1},
	} {
		if err := s.apply(a, now); err == nil {
			t.Fatal("invalid book accepted", a)
		}
	}
	apply(Action{Type: "book", ID: 0, Book: &zero, Value: 3})
	apply(Action{Type: "book", ID: 1, Book: &one, Value: 1})
	apply(Action{Type: "book", ID: 3, Book: &three, Value: 2})
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := s.view(now)
	for i, rating := range map[int]int{0: 3, 1: 1, 2: 2, 3: 2, 4: 0, 55: 1} {
		if c := v.Cards[i]; c.Rating == nil || *c.Rating != rating {
			t.Fatal(i, c)
		}
	}
	if v.BookNext[0] != 4 || v.BookNext[1] != 55 || v.Studied != 6 || !v.Cards[0].Star || v.Cards[30].Rating != nil || v.Cursor != 56 || v.Days[v.Today].New != before.Days[v.Today].New || !slices.Equal(v.Practice, before.Practice) {
		t.Fatal("book progress leaked into other modes")
	}
	s.path = dir + "/unavailable/progress.json"
	if s.apply(Action{Type: "book", ID: 4, Book: &zero, Value: 2}, now) == nil || s.state.BookNext[0] != 4 || *s.state.Cards[4].Rating != 0 {
		t.Fatal("book save rollback")
	}
}

func TestLegacyRatings(t *testing.T) {
	dir := t.TempDir()
	old := `{"goal":20,"cards":{"0":{"last":"2026-12-10","mastered":"2026-12-10"},"1":{"last":"2026-12-10","wrong":true,"due":"2026-12-11"},"2":{"star":true}},"days":{}}`
	if err := os.WriteFile(filepath.Join(dir, "progress.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r := s.state.Cards[0].Rating; r == nil || *r != 3 || s.state.Cards[1].Rating != nil {
		t.Fatal("legacy ratings")
	}
	n := -1
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, s.zone)
	if s.apply(Action{Type: "book", ID: 2, Book: &n}, now) == nil {
		t.Fatal("unseen word in reclassification")
	}
	if err := s.apply(Action{Type: "book", ID: 1, Book: &n, Value: 1}, now); err != nil {
		t.Fatal(err)
	}
	// 当天重新自评过的词计入当天计划练习池。
	if v := s.view(now); *v.Cards[1].Rating != 1 || v.Days[v.Today].Review != 1 || v.Days[v.Today].New != 0 || !slices.Contains(v.Practice, 1) {
		t.Fatal("reassessment")
	}
}

func TestAllRatingsCountOnce(t *testing.T) {
	s, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, s.zone)
	apply := func(a Action) {
		t.Helper()
		if err := s.apply(a, now); err != nil {
			t.Fatal(a, err)
		}
	}
	apply(Action{Type: "star", ID: 50})
	apply(Action{Type: "quiz", ID: 51, Value: 1})
	for i := 0; i < 4; i++ {
		apply(Action{Type: "grade", ID: i, Value: i})
		v := s.view(now)
		if v.Studied != i+1 || v.Days[v.Today].New != i+1 {
			t.Fatalf("rating %d: studied %d, new %d", i, v.Studied, v.Days[v.Today].New)
		}
	}
	now = now.AddDate(0, 0, 1)
	if v := s.view(now); v.Studied != 4 || v.Days[v.Today].New != 0 || !slices.Equal(v.Review, []int{0, 1, 2}) {
		t.Fatal("next day or review schedule")
	}
	apply(Action{Type: "grade", ID: 0, Value: 3})
	mastered := 3
	apply(Action{Type: "book", ID: 3, Book: &mastered, Value: 0})
	if v := s.view(now); v.Studied != 4 || v.Days[v.Today].New != 0 || v.Days[v.Today].Review != 2 || v.Cards[3].Due == "" {
		t.Fatal("review or reassessment altered study count")
	}
}
