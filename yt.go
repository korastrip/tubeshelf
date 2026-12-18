package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Ref is what a pasted link points to: a playlist, a video or a channel
// (whose playlists are imported).
type Ref struct {
	Kind string // KindPlaylist, KindVideo or KindChannel
	ID   string // the playlist's or the video's ID, the channel's path
}

const (
	KindPlaylist = "playlist"
	KindVideo    = "video"
	KindChannel  = "channel"
)

var (
	reListParam = regexp.MustCompile(`[?&]list=([A-Za-z0-9_-]{2,})`)
	reVideoID   = regexp.MustCompile(`(?:[?&]v=|youtu\.be/|/shorts/|/embed/|/live/)([A-Za-z0-9_-]{11})`)
	reChannel   = regexp.MustCompile(`youtube\.com/((?:@[^/?#\s]+)|(?:channel/UC[A-Za-z0-9_-]{22})|(?:c/[^/?#\s]+)|(?:user/[^/?#\s]+))`)
	reBareList  = regexp.MustCompile(`^(PL|OL|UU|FL|LL|WL|RD)[A-Za-z0-9_-]{0,}$`)
	reHandle    = regexp.MustCompile(`^@[A-Za-z0-9._-]{3,}$`)
)

// ParseRefs finds every playlist, video and channel in text: links one per
// line or separated by spaces, or bare playlist IDs and @handles. A link to
// a video in a playlist (watch?v=…&list=…) is the playlist. Links to
// Coursera's courses and programs are found too.
func ParseRefs(text string) []Ref {
	var out []Ref
	seen := map[Ref]bool{}
	add := func(r Ref) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, f := range strings.Fields(text) {
		f = strings.Trim(f, "<>\"'(),;")
		if r, ok := courseraRef(f); ok {
			add(r)
			continue
		}
		switch {
		case reListParam.MatchString(f):
			add(Ref{KindPlaylist, reListParam.FindStringSubmatch(f)[1]})
		case reVideoID.MatchString(f) && strings.Contains(f, "youtu"):
			add(Ref{KindVideo, reVideoID.FindStringSubmatch(f)[1]})
		case reChannel.MatchString(f):
			add(Ref{KindChannel, reChannel.FindStringSubmatch(f)[1]})
		case reHandle.MatchString(f):
			add(Ref{KindChannel, f})
		case len(f) >= 13 && reBareList.MatchString(f):
			add(Ref{KindPlaylist, f})
		}
	}
	return out
}

// URL is the page of a playlist or a video on YouTube, or of a course or
// a program on Coursera.
func (r Ref) URL() string {
	switch r.Kind {
	case KindCourse:
		return courseraSite + "/learn/" + r.ID
	case KindCertificate:
		return courseraSite + "/professional-certificates/" + r.ID
	case KindSpecialization:
		return courseraSite + "/specializations/" + r.ID
	case KindPlaylist:
		return "https://www.youtube.com/playlist?list=" + r.ID
	case KindVideo:
		return "https://www.youtube.com/watch?v=" + r.ID
	}
	return "https://www.youtube.com/" + r.ID
}

// Meta is what YouTube says of a playlist or a video.
type Meta struct {
	Title      string
	Channel    string
	ChannelURL string
	Avatar     string // the channel's picture
	Thumb      string // the first video's thumbnail, or the video's
	Count      int    // videos in a playlist, 0 if unknown; a course's modules, a program's courses
	// Outline is a course's modules or a program's courses, which the
	// preview lists.
	Outline *Track
}

// YouTube fetches what pages and oEmbed say, without an API key.
type YouTube struct {
	Client *http.Client
	// Base is where requests go, https://www.youtube.com unless a test
	// says otherwise.
	Base string

	// NoProbe keeps the thumbnails oEmbed gives, without asking for
	// sharper ones (tests).
	NoProbe bool

	mu      sync.Mutex
	avatars map[string]string // channel URL → picture
	slots   chan struct{}     // at most this many requests at once
}

func NewYouTube() *YouTube {
	return &YouTube{
		Client:  &http.Client{Timeout: 20 * time.Second},
		Base:    "https://www.youtube.com",
		avatars: map[string]string{},
		slots:   make(chan struct{}, 4),
	}
}

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

// ErrUnavailable is a playlist or a video YouTube does not show: private,
// deleted, or a list only its owner sees (Watch later, Liked videos).
var ErrUnavailable = errors.New("privée ou introuvable")

func (y *YouTube) get(ctx context.Context, u string) ([]byte, int, error) {
	return y.getIn(ctx, u, "fr,en;q=0.8")
}

// getIn gets u as a reader of lang would: YouTube gives the titles in
// it that their creators translated.
func (y *YouTube) getIn(ctx context.Context, u, lang string) ([]byte, int, error) {
	select {
	case y.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	defer func() { <-y.slots }()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", lang)
	// Past the cookie consent page that Europe gets first.
	req.Header.Set("Cookie", "SOCS=CAI; CONSENT=YES+")
	res, err := y.Client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return body, res.StatusCode, err
}

type oembed struct {
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	AuthorURL    string `json:"author_url"`
	ThumbnailURL string `json:"thumbnail_url"`
}

// Fetch returns what YouTube says of a playlist or a video, the channel's
// picture included.
func (y *YouTube) Fetch(ctx context.Context, r Ref) (Meta, error) {
	var m Meta
	body, code, err := y.get(ctx, y.Base+"/oembed?format=json&url="+url.QueryEscape(r.URL()))
	if err != nil {
		return m, err
	}
	switch {
	case code == 200:
		var o oembed
		if err := json.Unmarshal(body, &o); err != nil {
			return m, fmt.Errorf("oEmbed: %w", err)
		}
		m.Title, m.Channel, m.Thumb = o.Title, o.AuthorName, o.ThumbnailURL
		m.ChannelURL = y.absolute(o.AuthorURL)
	case code == 401 || code == 403 || code == 404 || code == 400:
		// Mixes and some lists have no oEmbed: their page may say more.
		if r.Kind != KindPlaylist {
			return m, ErrUnavailable
		}
	default:
		return m, fmt.Errorf("YouTube a répondu %d", code)
	}
	if r.Kind == KindPlaylist {
		page, code, err := y.get(ctx, y.pageURL(r.URL()))
		if err == nil && code == 200 {
			p := string(page)
			m.Count = videoCount(p)
			if m.Title == "" {
				m.Title = metaProperty(p, "og:title")
				m.Thumb = metaProperty(p, "og:image")
			}
			if m.ChannelURL == "" {
				if owner := reOwner.FindStringSubmatch(p); owner != nil {
					m.Channel = unescapeJSON(owner[1])
					m.ChannelURL = y.absolute(owner[2])
				}
			}
		}
		if m.Title == "" {
			return m, ErrUnavailable
		}
	}
	m.Thumb = y.bestThumb(ctx, m.Thumb)
	if m.ChannelURL != "" {
		m.Avatar = y.Avatar(ctx, m.ChannelURL)
	}
	return m, nil
}

func (y *YouTube) absolute(u string) string {
	if strings.HasPrefix(u, "/") {
		return "https://www.youtube.com" + u
	}
	return u
}

// Avatar returns the picture of the channel at channelURL, "" if its page
// has none; it asks each channel once.
func (y *YouTube) Avatar(ctx context.Context, channelURL string) string {
	y.mu.Lock()
	a, ok := y.avatars[channelURL]
	y.mu.Unlock()
	if ok {
		return a
	}
	page, code, err := y.get(ctx, y.pageURL(channelURL))
	if err != nil || code != 200 {
		return ""
	}
	a = metaProperty(string(page), "og:image")
	a = smallerAvatar(a)
	y.mu.Lock()
	y.avatars[channelURL] = a
	y.mu.Unlock()
	return a
}

// pageURL sends a request for a page of youtube.com to Base, which tests
// set to their own server.
func (y *YouTube) pageURL(u string) string {
	return strings.Replace(u, "https://www.youtube.com", y.Base, 1)
}

var rePlaylistID = regexp.MustCompile(`"playlistId":"([A-Za-z0-9_-]{16,})"`)

// ChannelPlaylists returns the IDs of the playlists a channel shows on its
// Playlists tab, as the page lists them.
func (y *YouTube) ChannelPlaylists(ctx context.Context, channel string) ([]string, error) {
	page, code, err := y.get(ctx, y.Base+"/"+strings.TrimPrefix(channel, "/")+"/playlists")
	if err != nil {
		return nil, err
	}
	if code != 200 {
		return nil, fmt.Errorf("chaîne introuvable (%d)", code)
	}
	var ids []string
	seen := map[string]bool{}
	for _, m := range rePlaylistID.FindAllStringSubmatch(string(page), -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			ids = append(ids, m[1])
		}
	}
	return ids, nil
}

var (
	reMeta = regexp.MustCompile(`<meta (?:property|name)="([^"]+)" content="([^"]*)"`)
	// The count in a playlist's header: "stats":[{"runs":[{"text":"14"},{"text":" videos"}…
	// or "content":"14 videos".
	reStats = regexp.MustCompile(`"stats":\[\{"runs":\[\{"text":"([\d\s.,  ]+)"`)
	reCount = regexp.MustCompile(`"content":"([\d\s.,  ]+) (?:videos|vidéos|video|vidéo)"`)
	reOwner = regexp.MustCompile(`"ownerText":\{"runs":\[\{"text":"((?:[^"\\]|\\.)*)","navigationEndpoint":\{[^{]*?"url":"(/[^"]+)"`)
)

func metaProperty(page, name string) string {
	for _, m := range reMeta.FindAllStringSubmatch(page, -1) {
		if m[1] == name {
			return html.UnescapeString(m[2])
		}
	}
	return ""
}

func videoCount(page string) int {
	for _, re := range []*regexp.Regexp{reStats, reCount} {
		if m := re.FindStringSubmatch(page); m != nil {
			digits := strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, m[1])
			if n, err := strconv.Atoi(digits); err == nil {
				return n
			}
		}
	}
	return 0
}

func unescapeJSON(s string) string {
	var out string
	if err := json.Unmarshal([]byte(`"`+s+`"`), &out); err != nil {
		return s
	}
	return out
}

var reThumbVideo = regexp.MustCompile(`i\.ytimg\.com/vi/([A-Za-z0-9_-]{11})/`)

// bestThumb returns the sharpest thumbnail YouTube has for the video of
// thumb, 16:9 without bars: hq720 or maxresdefault, 1280 pixels wide,
// else hqdefault (480, whose bars a card's cover crops).
func (y *YouTube) bestThumb(ctx context.Context, thumb string) string {
	m := reThumbVideo.FindStringSubmatch(thumb)
	if m == nil || y.NoProbe {
		return thumb
	}
	base := "https://i.ytimg.com/vi/" + m[1] + "/"
	for _, name := range []string{"hq720.jpg", "maxresdefault.jpg"} {
		req, err := http.NewRequestWithContext(ctx, "HEAD", base+name, nil)
		if err != nil {
			break
		}
		if res, err := y.Client.Do(req); err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				return base + name
			}
		}
	}
	return base + "hqdefault.jpg"
}

// smallerAvatar asks for the channel picture at 176 pixels rather than 900.
var reAvatarSize = regexp.MustCompile(`=s\d+-`)

func smallerAvatar(u string) string {
	return reAvatarSize.ReplaceAllString(u, "=s176-")
}
