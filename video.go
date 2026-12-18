package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What a video's page tells of it: its title, its channel, its length
// and its description, whose timestamps are its chapters.

// VideoInfo is what a video's page tells of it.
type VideoInfo struct {
	ID          string
	Title       string
	Channel     string
	Length      time.Duration
	Published   string
	Description string
	Chapters    []Chapter
}

// Chapter is a timestamp of a description and what follows it.
type Chapter struct {
	At    time.Duration
	Title string
}

var reBareVideoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// videoID reads a video's ID from a link or the ID itself.
func videoID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if reBareVideoID.MatchString(s) {
		return s, true
	}
	if m := reVideoID.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	return "", false
}

// Video reads a video's page.
func (y *YouTube) Video(ctx context.Context, id string) (VideoInfo, error) {
	page, code, err := y.get(ctx, y.Base+"/watch?v="+id)
	if err != nil {
		return VideoInfo{}, err
	}
	if code != 200 {
		return VideoInfo{}, ErrUnavailable
	}
	const mark = "ytInitialPlayerResponse = "
	i := bytes.Index(page, []byte(mark))
	if i < 0 {
		return VideoInfo{}, errors.New("page de la vidéo illisible")
	}
	var player struct {
		PlayabilityStatus struct {
			Status string `json:"status"`
		} `json:"playabilityStatus"`
		VideoDetails struct {
			Title            string `json:"title"`
			Author           string `json:"author"`
			LengthSeconds    string `json:"lengthSeconds"`
			ShortDescription string `json:"shortDescription"`
		} `json:"videoDetails"`
		Microformat struct {
			Renderer struct {
				PublishDate string `json:"publishDate"`
			} `json:"playerMicroformatRenderer"`
		} `json:"microformat"`
	}
	if err := json.NewDecoder(bytes.NewReader(page[i+len(mark):])).Decode(&player); err != nil {
		return VideoInfo{}, errors.New("page de la vidéo illisible")
	}
	d := player.VideoDetails
	if d.Title == "" {
		return VideoInfo{}, ErrUnavailable
	}
	secs, _ := strconv.Atoi(d.LengthSeconds)
	published, _, _ := strings.Cut(player.Microformat.Renderer.PublishDate, "T")
	return VideoInfo{
		ID:          id,
		Title:       d.Title,
		Channel:     d.Author,
		Length:      time.Duration(secs) * time.Second,
		Published:   published,
		Description: d.ShortDescription,
		Chapters:    chapters(d.ShortDescription),
	}, nil
}

var reChapter = regexp.MustCompile(`^\s*[(\[]?((?:\d+:)?\d{1,2}:\d{2})[)\]]?\s*[-–—:|]?\s*(.+)$`)

// chapters are the lines of a description that start with a timestamp,
// as YouTube reads them: the first at 0:00, and at least three.
func chapters(desc string) []Chapter {
	var out []Chapter
	for _, line := range strings.Split(desc, "\n") {
		m := reChapter.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, Chapter{parseLength(m[1]), strings.TrimSpace(m[2])})
	}
	if len(out) < 3 || out[0].At != 0 {
		return nil
	}
	return out
}

// parseLength reads a length as YouTube writes it (1:02:03, 12:34) or as
// Coursera does (12 min, 1 h, 1 h 05).
func parseLength(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.Contains(s, ":") {
		var d time.Duration
		for _, p := range strings.Split(s, ":") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return 0
			}
			d = d*60 + time.Duration(n)
		}
		return d * time.Second
	}
	var d time.Duration
	f := strings.Fields(s)
	for i := 0; i < len(f); i++ {
		n, err := strconv.Atoi(f[i])
		if err != nil {
			continue
		}
		unit := time.Minute
		if i+1 < len(f) && f[i+1] == "h" {
			unit = time.Hour
			i++
		}
		d += time.Duration(n) * unit
	}
	return d
}

// clock writes a timestamp as YouTube does: 4:05, 1:02:03.
func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return strconv.Itoa(s/3600) + ":" + pad2(s%3600/60) + ":" + pad2(s%60)
	}
	return strconv.Itoa(s/60) + ":" + pad2(s%60)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
