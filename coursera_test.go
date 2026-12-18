package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestParseCourseraRefs(t *testing.T) {
	text := `https://www.coursera.org/learn/technical-support-fundamentals/home/welcome
	https://www.coursera.org/professional-certificates/amazon-junior-software-developer?utm=x
	coursera.org/specializations/python https://www.coursera.org/learn/machine-learning
	https://www.coursera.org/learn/technical-support-fundamentals/lecture/F3fZT/program-introduction
	https://www.coursera.org/browse/computer-science
	www.coursera.org/programs/eightfold-pliic/specializations/google-golang?source=search
	https://www.coursera.org/programs/eightfold-pliic/learn/go-basics`
	got := ParseRefs(text)
	want := []Ref{
		{KindCourse, "technical-support-fundamentals"},
		{KindCertificate, "amazon-junior-software-developer"},
		{KindSpecialization, "python"},
		{KindCourse, "machine-learning"},
		{KindSpecialization, "google-golang"},
		{KindCourse, "go-basics"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("ParseRefs:\n got %v\nwant %v", got, want)
	}
	if u := (Ref{KindCertificate, "x"}).URL(); u != "https://www.coursera.org/professional-certificates/x" {
		t.Errorf("certificate URL %q", u)
	}
	if u := (Item{Kind: KindCourse, YTID: "x"}).OpenURL(); u != "https://www.coursera.org/learn/x/home/welcome" {
		t.Errorf("course opens on %q", u)
	}
}

// fakeCoursera answers with the pages and the API's answers saved in
// testdata, as Coursera gave them to a visitor (cut short). broken names
// what fails: "api" for the API, "page" for the pages.
func fakeCoursera(t *testing.T, broken string) *Coursera {
	file := func(w http.ResponseWriter, name string) {
		data, err := os.ReadFile(filepath.Join("testdata", "coursera", name))
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := r.URL.Query().Get("slug")
		api := strings.HasPrefix(r.URL.Path, "/api/")
		switch {
		case api && broken == "api", !api && broken == "page":
			w.WriteHeader(500)
		case r.URL.Path == "/api/onDemandCourses.v1" && slug == "technical-support-fundamentals":
			file(w, "course.json")
		case r.URL.Path == "/api/onDemandCourseMaterials.v2/" && slug == "technical-support-fundamentals":
			file(w, "materials.json")
		case r.URL.Path == "/api/onDemandSpecializations.v1" && slug == "amazon-junior-software-developer":
			file(w, "specialization.json")
		case r.URL.Path == "/learn/technical-support-fundamentals":
			file(w, "course.html")
		case r.URL.Path == "/professional-certificates/amazon-junior-software-developer":
			file(w, "certificate.html")
		case api:
			fmt.Fprint(w, `{"elements":[],"paging":{},"linked":{}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return &Coursera{Client: srv.Client(), Base: srv.URL}
}

func TestCourse(t *testing.T) {
	co, err := fakeCoursera(t, "").Course(t.Context(), "technical-support-fundamentals")
	if err != nil {
		t.Fatal(err)
	}
	if co.Title != "Technical Support Fundamentals" || co.Channel != "Google" || co.Count != 2 ||
		!strings.HasPrefix(co.Thumb, "https://") || !strings.HasPrefix(co.Avatar, "https://") {
		t.Errorf("course %+v", co.Meta)
	}
	m := co.Modules[0]
	if m.Name != "Introduction to IT" || len(m.Items) != 25 {
		t.Fatalf("first module %q, %d items", m.Name, len(m.Items))
	}
	first := m.Items[0]
	if first != (Lesson{ID: "F3fZT", Slug: "program-introduction", Name: "Program Introduction", Type: lessonVideo, Length: "5 min"}) {
		t.Errorf("first item %+v", first)
	}
	// The quizzes the API hides come from the page, in the lessons' order.
	var quiz Lesson
	for i, l := range m.Items {
		if l.ID == "pbXnT" {
			quiz = l
			if i != 5 {
				t.Errorf("the reflection is item %d", i)
			}
		}
	}
	if quiz.Type != lessonQuiz || quiz.Name != "Reflection: Your IT support path ahead" || quiz.Length != "8 min" {
		t.Errorf("quiz %+v", quiz)
	}
	if u := lessonURL("technical-support-fundamentals", first); u != "https://www.coursera.org/learn/technical-support-fundamentals/lecture/F3fZT/program-introduction" {
		t.Errorf("video URL %q", u)
	}
	if u := lessonURL("technical-support-fundamentals", quiz); u != "https://www.coursera.org/learn/technical-support-fundamentals/item/pbXnT" {
		t.Errorf("quiz URL %q", u)
	}
	types := map[string]int{}
	for _, md := range co.Modules {
		for _, l := range md.Items {
			types[l.Type]++
		}
	}
	if types[lessonVideo] == 0 || types[lessonReading] == 0 || types[lessonQuiz] == 0 {
		t.Errorf("types %v", types)
	}

	// Without the API, the page gives it all, grouped by type.
	co2, err := fakeCoursera(t, "api").Course(t.Context(), "technical-support-fundamentals")
	if err != nil || co2.Title != "Technical Support Fundamentals" || co2.Channel != "Google" || len(co2.Modules) != 2 || len(co2.Modules[0].Items) != len(m.Items) {
		t.Errorf("from the page: %+v, %d modules, %v", co2.Meta, len(co2.Modules), err)
	}
	// Without the page, the API's items only.
	co3, err := fakeCoursera(t, "page").Course(t.Context(), "technical-support-fundamentals")
	if err != nil || len(co3.Modules) != 2 || len(co3.Modules[0].Items) >= len(m.Items) || co3.Modules[0].Items[0].ID != "F3fZT" {
		t.Errorf("from the API: %d modules, %v", len(co3.Modules), err)
	}
	if _, err := fakeCoursera(t, "").Course(t.Context(), "nope"); err != ErrUnavailable {
		t.Errorf("a course that is not: %v", err)
	}
}

func TestProgram(t *testing.T) {
	for _, broken := range []string{"", "api"} {
		p, err := fakeCoursera(t, broken).Program(t.Context(), KindCertificate, "amazon-junior-software-developer")
		if err != nil {
			t.Fatal(broken, err)
		}
		if p.Title != "Amazon Junior Software Developer" || p.Channel != "Amazon" || p.Count != 7 || p.Thumb == "" {
			t.Errorf("%q: program %+v", broken, p.Meta)
		}
		if p.Courses[0].Slug != "introduction-to-software-development" || p.Courses[0].Name != "Introduction to Software Development" ||
			p.Courses[2].Slug != "developer-data-structures-and-algorithms" {
			t.Errorf("%q: courses %+v", broken, p.Courses)
		}
	}
	if _, err := fakeCoursera(t, "").Program(t.Context(), KindSpecialization, "nope"); err != ErrUnavailable {
		t.Errorf("a program that is not: %v", err)
	}
}

func TestLengths(t *testing.T) {
	for in, want := range map[string]string{"PT5M2S": "5 min", "PT50M": "50 min", "PT1H": "1 h", "PT1H5M": "1 h 05", "PT20S": "1 min", "": "", "x": ""} {
		if got := isoLength(in); got != want {
			t.Errorf("isoLength(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestOldLibrary loads a library written before Coursera: nothing is lost.
func TestOldLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	old := `{"spaces":[{"id":"s","name":"Mon space","color":7,"folders":[],"items":[{"id":"i1","kind":"playlist","ytid":"PLx","title":"T","channel":"C","channelUrl":"","avatar":"","thumb":"","count":2,"added":"2025-01-01T00:00:00Z","order":1}],
	"tracks":{"i1":{"videos":[{"id":"a","title":"A"},{"id":"b","title":"B"}],"watched":["a"],"fetched":"2025-01-01T00:00:00Z","originals":true}}}],"active":"s"}`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := loadLibrary(path)
	sp := lib.Spaces[0]
	if done, total := sp.progress("i1"); done != 1 || total != 2 || sp.item("i1").Title != "T" {
		t.Errorf("old library: %d/%d", done, total)
	}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), `"modules"`) || strings.Contains(string(data), `"courses"`) {
		t.Errorf("a playlist's track has modules: %s", data)
	}
}

// TestCoursePreview adds a course and a certificate, checks a course's
// items, and adds a certificate's course as a course.
func TestCoursePreview(t *testing.T) {
	a, _ := newTestApp(t)
	a.cr = fakeCoursera(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Advance(0)
	a.addLinks("https://www.coursera.org/learn/technical-support-fundamentals/home/welcome https://www.coursera.org/professional-certificates/amazon-junior-software-developer")
	var course, cert *Item
	for range 200 {
		tt.Advance(20 * time.Millisecond)
		course, cert = a.sp().has(KindCourse, "technical-support-fundamentals"), a.sp().has(KindCertificate, "amazon-junior-software-developer")
		if course != nil && cert != nil && !course.Loading && !cert.Loading {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if course == nil || course.Loading || course.Title != "Technical Support Fundamentals" || course.Channel != "Google" || course.Count != 2 {
		t.Fatalf("course %+v", course)
	}
	if cert.Title != "Amazon Junior Software Developer" || cert.Count != 7 {
		t.Fatalf("certificate %+v", cert)
	}
	// What was fetched is kept: the preview has it at once.
	if tr := a.sp().Tracks[course.ID]; tr == nil || len(tr.Modules) != 2 {
		t.Fatalf("course track %+v", tr)
	}
	tt.Advance(0)
	if !tt.HasText("Coursera") || !tt.HasText("2 modules") || !tt.HasText("7 cours") {
		t.Errorf("sidebar and cards: %q", tt.Texts())
	}
	a.goTo(navCourses)
	tt.Advance(0)
	if got := ui.Untrack(a.shown); len(got) != 1 || got[0].ID != course.ID {
		t.Errorf("courses shown %v", got)
	}

	a.preview.Set(course.ID)
	tt.Advance(0)
	if !tt.HasText("Introduction to IT") || !tt.HasText("Ouvrir sur Coursera") {
		t.Fatalf("course preview: %q", tt.Texts())
	}
	tt.Click("Introduction to IT")
	tt.Advance(0)
	if !tt.HasText("Program Introduction") || !tt.HasText("Reflection: Your IT support path ahead") {
		t.Fatalf("module opened: %q", tt.Texts())
	}
	a.toggleWatched(course.ID, "F3fZT")
	tt.Advance(0)
	if done, total := a.sp().progress(course.ID); done != 1 || total < 25 {
		t.Errorf("progress %d/%d", done, total)
	}
	if p, ok := a.sp().percent(course.ID); !ok || !tt.HasText(fmt.Sprintf("1/%d · %d %%", func() int { _, n := a.sp().progress(course.ID); return n }(), p)) {
		t.Errorf("progress shown: %q", tt.Texts())
	}

	a.preview.Set(cert.ID)
	tt.Advance(0)
	if !tt.HasText("Introduction to Software Development") || !tt.HasText("Application Development") {
		t.Fatalf("certificate preview: %q", tt.Texts())
	}
	c0 := a.sp().Tracks[cert.ID].Courses[0]
	a.toggleWatched(cert.ID, c0.Slug)
	if done, total := a.sp().progress(cert.ID); done != 1 || total != 7 {
		t.Errorf("certificate progress %d/%d", done, total)
	}
	a.addProgramCourse(cert.ID, c0)
	added := a.sp().has(KindCourse, c0.Slug)
	if added == nil || added.Title != c0.Name || a.preview.Peek() != added.ID || added.Channel != "Amazon" {
		t.Errorf("course added from the certificate: %+v, preview %q", added, a.preview.Peek())
	}

	// Saved and read again, the outlines and checks are there.
	data, _ := json.Marshal(a.lib)
	var lib Library
	json.Unmarshal(data, &lib)
	sp := lib.space(a.lib.Active)
	if done, _ := sp.progress(course.ID); done != 1 || len(sp.Tracks[cert.ID].Courses) != 7 {
		t.Errorf("read again: %d checked, %d courses", done, len(sp.Tracks[cert.ID].Courses))
	}
}
