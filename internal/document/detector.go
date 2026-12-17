// Package document interprets the metadata Paint makes available for a canvas.
package document

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

const (
	mainClass   = "742DEA58-ED6B-4402-BC11-20DFC6D08040"
	canvasClass = mainClass + "-E583090D-0E1A-43a2-977A-5266782BDE30"
)

// The zero value means unknown. A generic native caption also occurs with
// open tabs, so it cannot prove that the workspace is empty.
type Result struct {
	Name          string
	Width, Height int
	Source        string
	Workspace     bool
	CanvasOnly    bool // Title confirms a canvas but no reliable project identity.
}

type Detector interface {
	Detect([]monitor.Window) Result
}

type WindowDetector struct {
	ReadTitle func(monitor.Window) string
}

func (d WindowDetector) Detect(windows []monitor.Window) Result {
	for _, w := range windows {
		if w.Parent != 0 || w.Minimized || !w.Foreground || (w.ClassName != mainClass && w.ClassName != canvasClass) {
			continue
		}
		if doc := parseCaption(w.Title); doc.Name != "" {
			return doc
		}
		if d.ReadTitle != nil && w.ClassName == mainClass && w.Title == "CLIP STUDIO PAINT" {
			doc := parseRecognized(d.ReadTitle(w))
			if doc.Workspace {
				for _, other := range windows {
					if other.ClassName == canvasClass {
						return Result{}
					}
				}
			}
			return doc
		}
	}
	return Result{}
}

// The title reports display names without the extension, including for saved
// files. Neither a trailing star nor a name like Illustration proves save state.
var caption = regexp.MustCompile(`(?i)^(.+?)\s+\(\s*([0-9]{1,6})\s*[x×]\s*([0-9]{1,6})\s*px\s+[0-9]+(?:[.,][0-9]+)?\s*dpi\s+[0-9]+(?:[.,][0-9]+)?\s*%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

func parseCaption(title string) Result {
	match := caption.FindStringSubmatch(strings.TrimSpace(title))
	if match == nil {
		return Result{}
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(match[1]), "*"))
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	w, _ := strconv.Atoi(match[2])
	h, _ := strconv.Atoi(match[3])
	if !ValidLabel(name) || w == 0 || h == 0 {
		return Result{}
	}
	return Result{Name: name, Width: w, Height: h, Source: "caption"}
}

// ValidLabel also guards manual labels, which are public text.
func ValidLabel(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" && s != "." && s != ".." &&
		!strings.ContainsAny(s, `\/:*?"<>|`) && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}

// OCR can misread digits in the size/zoom block. Use it only as evidence
// of a canvas, and require agreement on the display name at multiple scales.
var recognized = regexp.MustCompile(`(?i)^(.+?)\s*\(\s*[0-9]{1,6}\s*[x×]\s*[[:alnum:]]{1,8}\s*px\s*[^()]{1,40}%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

// Windows OCR can drop everything through the width, or read the opening
// parenthesis as a digit. Require Paint's pixel, DPI and zoom fields before
// accepting a nameless reading. Never extract their values for display.
var canvasSuffix = regexp.MustCompile(`(?i)[x×]\s*[[:alnum:]]{1,8}\s*px\s*[[:alnum:].,]{1,10}\s*dpi\s*[0-9][0-9.,]{0,7}\s*%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

func parseRecognized(lines string) Result {
	parts := strings.Split(strings.TrimSpace(lines), "\n")
	if len(parts) == 3 {
		first := strings.TrimSpace(parts[0])
		if (first == "CLIP STUDIO PAINT PRO" || first == "CLIP STUDIO PAINT EX") &&
			strings.TrimSpace(parts[1]) == first && strings.TrimSpace(parts[2]) == first {
			return Result{Source: "ocr", Workspace: true}
		}
	}
	var name string
	matches, layouts := 0, 0
	conflict := false
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if canvasSuffix.MatchString(line) {
			layouts++
		}
		m := recognized.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		candidate := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "*"))
		if !ValidLabel(candidate) || (matches > 0 && candidate != name) {
			conflict = true
			continue
		}
		name = candidate
		matches++
	}
	if matches >= 2 && !conflict {
		return Result{Name: name, Source: "ocr"}
	}
	if layouts >= 2 {
		return Result{CanvasOnly: true, Source: "ocr"}
	}
	return Result{}
}
