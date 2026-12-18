package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Coursera's courses and programs (professional certificates and
// specializations), read without an account: its public JSON API gives a
// course's modules, lessons, videos and readings in order; the course's
// public page gives what the API hides from visitors, its quizzes and
// exercises, which the lessons' order still places.

const (
	KindCourse         = "course"
	KindCertificate    = "certificate"    // /professional-certificates/…
	KindSpecialization = "specialization" // /specializations/…
)

const courseraSite = "https://www.coursera.org"

// isCoursera tells whether kind is one of Coursera's.
func isCoursera(kind string) bool {
	return kind == KindCourse || kind == KindCertificate || kind == KindSpecialization
}

// isProgram tells whether kind is a program of courses.
func isProgram(kind string) bool { return kind == KindCertificate || kind == KindSpecialization }

var (
	// An organization's catalog puts its own path first:
	// /programs/<organization>/learn/…, /programs/<organization>/specializations/…
	reCourseLink  = regexp.MustCompile(`coursera\.org/(?:programs/[A-Za-z0-9_-]+/)?learn/([A-Za-z0-9_-]+)`)
	reProgramLink = regexp.MustCompile(`coursera\.org/(?:programs/[A-Za-z0-9_-]+/)?(professional-certificates|specializations)/([A-Za-z0-9_-]+)`)
)

// courseraRef reads a link to a course or a program, if f is one.
func courseraRef(f string) (Ref, bool) {
	if m := reCourseLink.FindStringSubmatch(f); m != nil {
		return Ref{KindCourse, m[1]}, true
	}
	if m := reProgramLink.FindStringSubmatch(f); m != nil {
		if m[1] == "specializations" {
			return Ref{KindSpecialization, m[2]}, true
		}
		return Ref{KindCertificate, m[2]}, true
	}
	return Ref{}, false
}

// Module is a week of a course: its items in order.
type Module struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Items []Lesson `json:"items"`
}

// Lesson is an item of a course: a video, a reading, a quiz…
type Lesson struct {
	ID     string `json:"id"`
	Slug   string `json:"slug,omitempty"`
	Name   string `json:"name"`
	Type   string `json:"type"` // one of the lesson… constants
	Length string `json:"length,omitempty"`
}

// The types of lessons, as the app tells them apart.
const (
	lessonVideo   = "video"
	lessonReading = "reading"
	lessonQuiz    = "quiz"
	lessonLab     = "lab"
	lessonOther   = "other"
)

// ProgramCourse is a course of a program, its modules once asked for.
type ProgramCourse struct {
	ID      string   `json:"id"`
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Photo   string   `json:"photo,omitempty"`
	Modules []Module `json:"modules,omitempty"`
}

// lessonURL is the page of a course's item on Coursera. Videos and
// readings have their own path; the others go through /item/, which
// Coursera sends on to the item's page, whatever its kind.
func lessonURL(course string, l Lesson) string {
	base := courseraSite + "/learn/" + course
	switch l.Type {
	case lessonVideo:
		if l.Slug != "" {
			return base + "/lecture/" + l.ID + "/" + l.Slug
		}
	case lessonReading:
		if l.Slug != "" {
			return base + "/supplement/" + l.ID + "/" + l.Slug
		}
	}
	return base + "/item/" + l.ID
}

// lessonType reads the type the API or the page gives an item.
func lessonType(t string) string {
	switch strings.ToLower(t) {
	case "lecture":
		return lessonVideo
	case "supplement":
		return lessonReading
	case "assignment", "quiz", "exam", "staffgraded", "assignment-submission", "peer", "gradedpeer", "discussionprompt":
		return lessonQuiz
	case "app_item", "ungradedlab", "gradedlab", "programming", "gradedprogramming", "ungradedprogramming", "lab", "notebook", "workspace", "gradedlti", "ungradedlti":
		return lessonLab
	}
	return lessonOther
}

// Coursera reads Coursera's public pages and API, without an account.
type Coursera struct {
	Client *http.Client
	// Base is where requests go, https://www.coursera.org unless a test
	// says otherwise.
	Base string
}

func NewCoursera() *Coursera {
	return &Coursera{Client: &http.Client{Timeout: 30 * time.Second}, Base: courseraSite}
}

func (c *Coursera) get(ctx context.Context, path string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.Base+path, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en")
	res, err := c.Client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	return body, res.StatusCode, err
}

// getJSON gets path and decodes its JSON into v.
func (c *Coursera) getJSON(ctx context.Context, path string, v any) error {
	body, code, err := c.get(ctx, path)
	if err != nil {
		return err
	}
	if code != 200 {
		return fmt.Errorf("Coursera a répondu %d", code)
	}
	return json.Unmarshal(body, v)
}

// Course is what Coursera says of a course: its card and its modules.
type Course struct {
	Meta
	Modules []Module
}

// Program is what Coursera says of a program: its card and its courses.
type Program struct {
	Meta
	Courses []ProgramCourse
}

type cPartner struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ShortName  string `json:"shortName"`
	SquareLogo string `json:"squareLogo"`
}

// partnerOf is the partner's name, page and logo, of the first of ids.
func partnerOf(ids []string, partners []cPartner, m *Meta) {
	for _, id := range ids {
		for _, p := range partners {
			if p.ID == id {
				m.Channel, m.Avatar = p.Name, secure(p.SquareLogo)
				if p.ShortName != "" {
					m.ChannelURL = courseraSite + "/partners/" + p.ShortName
				}
				return
			}
		}
	}
}

// secure asks for an image over https, as App Transport Security wants.
func secure(u string) string {
	if rest, ok := strings.CutPrefix(u, "http://"); ok {
		return "https://" + rest
	}
	return u
}

// Course fetches a course: the API for its card and its outline, the page
// for what the API hides, or for all of it if the API fails.
func (c *Coursera) Course(ctx context.Context, slug string) (Course, error) {
	var (
		wg             sync.WaitGroup
		info           Course
		infoErr        error
		modules        []apiModuleOut
		matErr         error
		page           apollo
		pageCode       int
		pageErr        error
		escaped        = url.QueryEscape(slug)
		materialFields = "moduleIds,onDemandCourseMaterialModules.v1(name,slug,lessonIds),onDemandCourseMaterialLessons.v1(name,slug,itemIds),onDemandCourseMaterialItems.v2(name,slug,timeCommitment,contentSummary,lessonId,moduleId)"
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		var r struct {
			Elements []struct {
				ID         string   `json:"id"`
				Name       string   `json:"name"`
				PromoPhoto string   `json:"promoPhoto"`
				PartnerIDs []string `json:"partnerIds"`
			} `json:"elements"`
			Linked struct {
				Partners []cPartner `json:"partners.v1"`
			} `json:"linked"`
		}
		infoErr = c.getJSON(ctx, "/api/onDemandCourses.v1?q=slug&slug="+escaped+"&fields=name,promoPhoto,partnerIds,partners.v1(name,shortName,squareLogo)&includes=partnerIds", &r)
		if infoErr == nil && len(r.Elements) == 0 {
			infoErr = ErrUnavailable
		}
		if infoErr == nil {
			e := r.Elements[0]
			info.Title, info.Thumb = strings.TrimSpace(e.Name), secure(e.PromoPhoto)
			partnerOf(e.PartnerIDs, r.Linked.Partners, &info.Meta)
		}
	}()
	go func() {
		defer wg.Done()
		var r apiMaterials
		matErr = c.getJSON(ctx, "/api/onDemandCourseMaterials.v2/?q=slug&slug="+escaped+"&includes=modules,lessons,items&fields="+url.QueryEscape(materialFields), &r)
		if matErr == nil {
			modules = r.outline()
		}
	}()
	go func() {
		defer wg.Done()
		var body []byte
		body, pageCode, pageErr = c.get(ctx, "/learn/"+escaped)
		if pageErr == nil && pageCode == 200 {
			page = readApollo(body)
		}
	}()
	wg.Wait()

	cp := page.find("DescriptionPage_CoursePage", "slug", slug)
	if infoErr != nil {
		if cp == nil {
			if pageErr != nil {
				return info, pageErr
			}
			return info, ErrUnavailable
		}
		info.Title, info.Thumb = str(cp["name"]), secure(str(cp["photoUrl"]))
		for _, p := range page.refs(cp["partners"]) {
			info.Channel, info.Avatar = str(p["name"]), secure(str(p["squareLogo"]))
			break
		}
	}
	// The page's items: what the API hides, as its quizzes, is found
	// there by its ID.
	pageItems := map[string]Lesson{}
	var pageModules []Module
	if cp != nil {
		material, _ := cp["material"].(map[string]any)
		for _, w := range page.refs(material["weeks"]) {
			mod := Module{ID: str(w["id"]), Name: strings.TrimSpace(str(w["name"]))}
			for _, kind := range []string{"lectures", "supplements", "assessments"} {
				for _, it := range page.refs(w[kind]) {
					l := Lesson{ID: str(it["id"]), Slug: str(it["slug"]), Name: strings.TrimSpace(str(it["name"])),
						Type: lessonType(str(it["typeName"])), Length: isoLength(str(it["duration"]))}
					pageItems[l.ID] = l
					mod.Items = append(mod.Items, l)
				}
			}
			pageModules = append(pageModules, mod)
		}
	}
	if matErr == nil && len(modules) > 0 {
		for _, m := range modules {
			mod := Module{ID: m.ID, Name: m.Name}
			for _, it := range m.Items {
				if it.Name == "" {
					l, ok := pageItems[it.ID]
					if !ok {
						continue
					}
					it = l
				}
				mod.Items = append(mod.Items, it)
			}
			info.Modules = append(info.Modules, mod)
		}
	} else {
		info.Modules = pageModules
	}
	info.Count = len(info.Modules)
	return info, nil
}

// apiMaterials is onDemandCourseMaterials.v2's answer.
type apiMaterials struct {
	Elements []struct {
		ModuleIDs []string `json:"moduleIds"`
	} `json:"elements"`
	Linked struct {
		Modules []struct {
			ID        string   `json:"id"`
			Name      string   `json:"name"`
			LessonIDs []string `json:"lessonIds"`
		} `json:"onDemandCourseMaterialModules.v1"`
		Lessons []struct {
			ID      string   `json:"id"`
			ItemIDs []string `json:"itemIds"`
		} `json:"onDemandCourseMaterialLessons.v1"`
		Items []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			Slug           string `json:"slug"`
			TimeCommitment int64  `json:"timeCommitment"`
			ContentSummary struct {
				TypeName string `json:"typeName"`
			} `json:"contentSummary"`
		} `json:"onDemandCourseMaterialItems.v2"`
	} `json:"linked"`
}

// apiModuleOut is a module as the API orders it: the items it hides have
// their ID alone.
type apiModuleOut struct {
	ID, Name string
	Items    []Lesson
}

func (r apiMaterials) outline() []apiModuleOut {
	if len(r.Elements) == 0 {
		return nil
	}
	modules := map[string]int{}
	for i, m := range r.Linked.Modules {
		modules[m.ID] = i
	}
	lessons := map[string]int{}
	for i, l := range r.Linked.Lessons {
		lessons[l.ID] = i
	}
	items := map[string]int{}
	for i, it := range r.Linked.Items {
		items[it.ID] = i
	}
	var out []apiModuleOut
	for _, id := range r.Elements[0].ModuleIDs {
		mi, ok := modules[id]
		if !ok {
			continue
		}
		m := r.Linked.Modules[mi]
		mod := apiModuleOut{ID: m.ID, Name: strings.TrimSpace(m.Name)}
		for _, lid := range m.LessonIDs {
			li, ok := lessons[lid]
			if !ok {
				continue
			}
			for _, iid := range r.Linked.Lessons[li].ItemIDs {
				ii, ok := items[iid]
				if !ok {
					mod.Items = append(mod.Items, Lesson{ID: iid})
					continue
				}
				it := r.Linked.Items[ii]
				mod.Items = append(mod.Items, Lesson{ID: it.ID, Slug: it.Slug, Name: strings.TrimSpace(it.Name),
					Type: lessonType(it.ContentSummary.TypeName), Length: minutes(time.Duration(it.TimeCommitment) * time.Millisecond)})
			}
		}
		out = append(out, mod)
	}
	return out
}

// Program fetches a program's courses, in their order: from the API, else
// from its page.
func (c *Coursera) Program(ctx context.Context, kind, slug string) (Program, error) {
	var p Program
	var r struct {
		Elements []struct {
			Name       string   `json:"name"`
			Logo       string   `json:"logo"`
			CourseIDs  []string `json:"courseIds"`
			PartnerIDs []string `json:"partnerIds"`
		} `json:"elements"`
		Linked struct {
			Courses []struct {
				ID       string `json:"id"`
				Slug     string `json:"slug"`
				Name     string `json:"name"`
				PhotoURL string `json:"photoUrl"`
			} `json:"courses.v1"`
			Partners []cPartner `json:"partners.v1"`
		} `json:"linked"`
	}
	err := c.getJSON(ctx, "/api/onDemandSpecializations.v1?q=slug&slug="+url.QueryEscape(slug)+
		"&fields=name,logo,courseIds,partnerIds,courses.v1(name,slug,photoUrl),partners.v1(name,shortName,squareLogo)&includes=courseIds,partnerIds", &r)
	if err == nil && len(r.Elements) > 0 {
		e := r.Elements[0]
		p.Title, p.Thumb = strings.TrimSpace(e.Name), secure(e.Logo)
		partnerOf(e.PartnerIDs, r.Linked.Partners, &p.Meta)
		for _, id := range e.CourseIDs {
			for _, pc := range r.Linked.Courses {
				if pc.ID == id {
					p.Courses = append(p.Courses, ProgramCourse{ID: pc.ID, Slug: pc.Slug, Name: pc.Name, Photo: secure(pc.PhotoURL)})
				}
			}
		}
		p.Count = len(p.Courses)
		c.withModules(ctx, &p)
		return p, nil
	}
	body, code, gerr := c.get(ctx, Ref{kind, slug}.URL()[len(courseraSite):])
	if gerr != nil {
		return p, gerr
	}
	page := readApollo(body)
	sp := page.find("DescriptionPage_SpecializationPage", "slug", slug)
	if code != 200 || sp == nil {
		return p, ErrUnavailable
	}
	p.Title, p.Thumb = str(sp["name"]), secure(str(sp["cardImageUrl"]))
	for _, pt := range page.refs(sp["partners"]) {
		p.Channel, p.Avatar = str(pt["name"]), secure(str(pt["squareLogo"]))
		break
	}
	for _, co := range page.refs(sp["courses"]) {
		p.Courses = append(p.Courses, ProgramCourse{ID: str(co["id"]), Slug: str(co["slug"]), Name: str(co["name"]), Photo: secure(str(co["photoUrl"]))})
	}
	p.Count = len(p.Courses)
	c.withModules(ctx, &p)
	return p, nil
}

// withModules fetches the modules of a program's courses, all at once, so
// that the preview lists their items and counts them. A course that fails
// keeps none: it is fetched again when opened.
func (c *Coursera) withModules(ctx context.Context, p *Program) {
	var wg sync.WaitGroup
	for i := range p.Courses {
		wg.Add(1)
		go func(pc *ProgramCourse) {
			defer wg.Done()
			if co, err := c.Course(ctx, pc.Slug); err == nil {
				pc.Modules = co.Modules
			}
		}(&p.Courses[i])
	}
	wg.Wait()
}

// apollo is the state a Coursera page embeds, its objects by key.
type apollo map[string]map[string]any

// readApollo reads window.__APOLLO_STATE__ in a page, nil if it has none.
func readApollo(page []byte) apollo {
	_, rest, ok := bytes.Cut(page, []byte("window.__APOLLO_STATE__"))
	if !ok {
		return nil
	}
	_, rest, ok = bytes.Cut(rest, []byte("="))
	if !ok {
		return nil
	}
	var st apollo
	if json.NewDecoder(bytes.NewReader(rest)).Decode(&st) != nil {
		return nil
	}
	return st
}

// find is the object of type typename whose field is value.
func (st apollo) find(typename, field, value string) map[string]any {
	for _, v := range st {
		if v["__typename"] == typename && str(v[field]) == value {
			return v
		}
	}
	return nil
}

// refs follows a list of references to the objects they name.
func (st apollo) refs(v any) []map[string]any {
	list, _ := v.([]any)
	var out []map[string]any
	for _, r := range list {
		m, _ := r.(map[string]any)
		if key := str(m["__ref"]); key != "" {
			if o := st[key]; o != nil {
				out = append(out, o)
			}
		}
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

var reISO = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$`)

// isoLength reads an ISO 8601 length, as PT1H5M2S.
func isoLength(s string) string {
	m := reISO.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	var d time.Duration
	for i, unit := range []time.Duration{time.Hour, time.Minute, time.Second} {
		if n, err := strconv.Atoi(m[i+1]); err == nil {
			d += time.Duration(n) * unit
		}
	}
	return minutes(d)
}

// minutes writes a length as Coursera does, rounded to the minute.
func minutes(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	n := int((d + 30*time.Second) / time.Minute)
	switch {
	case n < 1:
		return "1 min"
	case n < 60:
		return itoa(n) + " min"
	case n%60 == 0:
		return itoa(n/60) + " h"
	}
	return fmt.Sprintf("%d h %02d", n/60, n%60)
}

// fetchRef asks YouTube or Coursera what r is.
func fetchRef(ctx context.Context, yt *YouTube, cr *Coursera, r Ref) (Meta, error) {
	if cr == nil {
		cr = NewCoursera()
	}
	switch {
	case r.Kind == KindCourse:
		co, err := cr.Course(ctx, r.ID)
		co.Meta.Outline = &Track{Modules: co.Modules, Fetched: time.Now()}
		return co.Meta, err
	case isProgram(r.Kind):
		p, err := cr.Program(ctx, r.Kind, r.ID)
		p.Meta.Outline = &Track{Courses: p.Courses, Fetched: time.Now()}
		return p.Meta, err
	}
	return yt.Fetch(ctx, r)
}

// keepOutline puts what was fetched of a course or a program in its track,
// keeping what was checked and the modules of a program's courses already
// fetched.
func (sp *Space) keepOutline(itemID string, o *Track) {
	if o == nil || (len(o.Modules) == 0 && len(o.Courses) == 0) {
		return
	}
	if sp.Tracks == nil {
		sp.Tracks = map[string]*Track{}
	}
	t := sp.Tracks[itemID]
	if t == nil {
		t = &Track{}
		sp.Tracks[itemID] = t
	}
	old := map[string][]Module{}
	for _, c := range t.Courses {
		old[c.Slug] = c.Modules
	}
	t.Modules, t.Courses, t.Fetched = o.Modules, o.Courses, o.Fetched
	for i, c := range t.Courses {
		if len(c.Modules) == 0 {
			t.Courses[i].Modules = old[c.Slug]
		}
	}
}
