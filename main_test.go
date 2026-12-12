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

func TestHTTP(t *testing.T) {
	s, err := openServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := s.handler("testing-only")
	for _, tc := range []struct {
		path, body, origin string
		auth               bool
		want               int
	}{
		{"/", "", "", false, 401}, {"/", "", "", true, 200}, {"/api/words", "", "", true, 200},
		{"/progress.json", "", "", true, 404}, {"/api/progress", `{"type":"grade","id":1000}`, "", true, 400},
		{"/api/progress", `{"type":"goal","value":0}`, "", true, 400},
		{"/api/progress", `{"type":"star"}`, "https://other.example", true, 403},
		{"/api/progress", `{"type":"star"}`, "", true, 200},
		{"/api/progress", `{"type":"grade","revision":0}`, "", true, 409},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		if tc.auth {
			r.SetBasicAuth("study", "testing-only")
		}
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
	plan(true)
	check(0, 1, 2)
	apply(Action{Type: "grade", ID: 0, Value: 3})
	apply(Action{Type: "grade", ID: 1, Value: 0})
	check(0, 1, 2)
	apply(Action{Type: "seek", ID: 10})
	apply(Action{Type: "sequence", ID: 10, Value: 0})
	check(0, 1, 2)
	plan(false)
	check(10)
	apply(Action{Type: "sequence", ID: 11, Value: 3})
	apply(Action{Type: "quiz", ID: 11, Value: 1})
	check(10, 11)
	s, err = openServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	check(10, 11)
	apply(Action{Type: "seek", ID: 998})
	check(998, 999)
	apply(Action{Type: "sequence", ID: 998, Value: 1})
	check(998)
	apply(Action{Type: "sequence", ID: 999, Value: 3})
	check(998, 999)
	plan(true)
	check(0, 1, 2)
	now = now.AddDate(0, 0, 1)
	check(1, 10, 998, 2, 3, 4)
	apply(Action{Type: "grade", ID: 1, Value: 3})
	check(1, 10, 998, 2, 3, 4)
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
	r := httptest.NewRequest("GET", "/audio/uk/21.mp3", nil)
	r.SetBasicAuth("study", "demo")
	r.Header.Set("Range", "bytes=0-63")
	rec := httptest.NewRecorder()
	s.handler("demo").ServeHTTP(rec, r)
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
	if v := s.view(now); *v.Cards[1].Rating != 1 || v.Days[v.Today].Review != 1 || v.Days[v.Today].New != 0 || slices.Contains(v.Practice, 1) {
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
