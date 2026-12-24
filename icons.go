package main

import "github.com/egoist/mygo/ui"

// Line icons on a 24×24 grid, after Lucide, drawn in the text's color.
var iconPaths = map[string]string{
	"sidebar":    `<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16"/>`,
	"plus":       `<path d="M12 5v14M5 12h14"/>`,
	"plusc":      `<circle cx="12" cy="12" r="9"/><path d="M12 8v8M8 12h8"/>`,
	"grid":       `<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>`,
	"cards":      `<rect x="3" y="5" width="8" height="14" rx="2"/><rect x="13" y="5" width="8" height="8" rx="2"/><path d="M13 17h8"/>`,
	"list":       `<path d="M4 6h16M4 12h16M4 18h16"/>`,
	"sort":       `<path d="m7 4-3 3M7 4l3 3M7 4v16M17 20l-3-3M17 20l3-3M17 20V4"/>`,
	"search":     `<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`,
	"more":       `<circle cx="12" cy="12" r="9"/><path d="M8 12h.01M12 12h.01M16 12h.01"/>`,
	"sliders":    `<path d="M4 7h9M19 7h1M4 17h1M11 17h9"/><circle cx="16" cy="7" r="2.6"/><circle cx="8" cy="17" r="2.6"/>`,
	"keyboard":   `<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10"/>`,
	"docs":       `<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M9 7h6M9 11h6M9 15h4"/>`,
	"all":        `<rect x="3" y="4" width="18" height="14" rx="3"/><path d="m10 8.5 5 2.5-5 2.5z"/><path d="M7 21h10"/>`,
	"pin":        `<path d="M12 17v5M9 10.8V5h6v5.8l2.4 3.4c.4.6 0 1.4-.7 1.4H7.3c-.7 0-1.1-.8-.7-1.4z"/><path d="M8 5h8"/>`,
	"pinoff":     `<path d="M12 17v5M15 9.3V5h-6v.9M8 5h8M3 3l18 18M9 10.8l-2.4 3.4c-.4.6 0 1.4.7 1.4H16"/>`,
	"inbox":      `<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z"/>`,
	"clock":      `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`,
	"folder":     `<path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/>`,
	"folderadd":  `<path d="M12 10v6M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`,
	"chev":       `<path d="m9 6 6 6-6 6"/>`,
	"folderopen": `<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>`,
	"back":       `<path d="m15 6-6 6 6 6"/>`,
	"hash":       `<path d="M4 9h16M4 15h16M10 3 8 21M16 3l-2 18"/>`,
	"chevdown":   `<path d="m6 9 6 6 6-6"/>`,
	"playlist":   `<path d="M3 6h12M3 12h12M3 18h7"/><path d="m16 15 5 3-5 3z"/>`,
	"play":       `<path d="m7 4 13 8-13 8z"/>`,
	"download":   `<path d="M12 3v12M7 10l5 5 5-5M5 21h14"/>`,
	"home":       `<path d="M3 10.5 12 3l9 7.5"/><path d="M5 9v10a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V9"/><path d="M10 21v-6h4v6"/>`,
	"external":   `<path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`,
	"trash":      `<path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>`,
	"edit":       `<path d="M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`,
	"refresh":    `<path d="M21 12a9 9 0 1 1-2.6-6.4L21 8M21 3v5h-5"/>`,
	"link":       `<path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/>`,
	"x":          `<path d="M18 6 6 18M6 6l12 12"/>`,
	"check":      `<path d="m5 12 5 5L20 7"/>`,
	"alert":      `<path d="M12 9v4M12 17h.01"/><path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/>`,
	"move":       `<path d="M2 9V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.7.9l.8 1.2a2 2 0 0 0 1.7.9H20a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H11"/><path d="m5 15 3 3-3 3M2 18h6"/>`,
	"chart":      `<path d="M3 3v18h18"/><path d="M8 17v-5M13 17V8M18 17v-9"/>`,
	"sparkles":   `<path d="M12 3 13.9 8.1 19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M19 3v4M17 5h4"/>`,
	"user":       `<circle cx="12" cy="8" r="4"/><path d="M4 21c1-4 4-6 8-6s7 2 8 6"/>`,
	"sun":        `<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M6.3 17.7l-1.4 1.4M19.1 4.9l-1.4 1.4"/>`,
	"school":     `<path d="M22 10 12 5 2 10l10 5z"/><path d="M6 12v5c3 2.5 9 2.5 12 0v-5M22 10v6"/>`,
	"award":      `<circle cx="12" cy="9" r="6"/><path d="m8.5 13.9-1.5 8.1 5-3 5 3-1.5-8.1"/>`,
	"book":       `<path d="M4 19.5V5a2 2 0 0 1 2-2h14v15H6.5a2.5 2.5 0 0 0 0 5H20"/>`,
	"quiz":       `<rect x="5" y="4" width="14" height="17" rx="2"/><path d="M9 4V3h6v1M9 12l2 2 4-4"/>`,
	"lab":        `<path d="m8 9-4 3 4 3M16 9l4 3-4 3M14 5l-4 14"/>`,
	"dot":        `<circle cx="12" cy="12" r="3"/>`,
	"moon":       `<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`,
	"pause":      `<path d="M8 5v14M16 5v14"/>`,
	"back10":     `<path d="M3 12a9 9 0 1 0 2.6-6.4L3 8M3 3v5h5"/><path d="M9 10v5M12 11.5a1.5 1.5 0 0 1 3 0v2a1.5 1.5 0 0 1-3 0z"/>`,
	"ahead10":    `<path d="M21 12a9 9 0 1 1-2.6-6.4L21 8M21 3v5h-5"/><path d="M9 10v5M12 11.5a1.5 1.5 0 0 1 3 0v2a1.5 1.5 0 0 1-3 0z"/>`,
	"volume":     `<path d="M11 5 6.5 9H3v6h3.5l4.5 4z"/><path d="M15.5 9a4.5 4.5 0 0 1 0 6M18.5 6a9 9 0 0 1 0 12"/>`,
	"mute":       `<path d="M11 5 6.5 9H3v6h3.5l4.5 4z"/><path d="m16 9.5 5 5M21 9.5l-5 5"/>`,
	"subtitles":  `<rect x="3" y="5" width="18" height="14" rx="3"/><path d="M7 12h4M14 12h3M7 15.5h6M16 15.5h1"/>`,
	"float":      `<path d="M21 11V7a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h5"/><rect x="13" y="14" width="8" height="6" rx="1.5"/>`,
	"expand":     `<path d="M14 4h6v6M10 20H4v-6M20 4l-7 7M4 20l7-7"/>`,
	"bell":       `<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>`,
}

var iconCache = map[string]*ui.SVG{}

// icon returns the icon called name, parsed once.
func icon(name string) *ui.SVG {
	if v, ok := iconCache[name]; ok {
		return v
	}
	body, ok := iconPaths[name]
	if !ok {
		body = iconPaths["x"]
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	iconCache[name] = svg
	return svg
}

// filledFolder is a folder icon filled with its color, as Finder's.
func filledFolder() *ui.SVG {
	if v, ok := iconCache["folder-filled"]; ok {
		return v
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/></svg>`))
	iconCache["folder-filled"] = svg
	return svg
}
