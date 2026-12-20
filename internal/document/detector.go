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
	CanvasOnly    bool     // Title confirms a canvas but no reliable project identity.
	WorkTime      WorkTime // Populated after resolution, never part of project identity.
	dockedSize    [2]int   // Cross-checked OCR, never used for identity or storage.
}

// Dimensions keeps a single OCR reading out of public activity. The native
// size remains the only one eligible for storage.
func (r Result) Dimensions(allowDocked bool) (int, int) {
	switch {
	case r.Source == "caption":
		return r.Width, r.Height
	case r.Source == "ocr" && allowDocked:
		return r.dockedSize[0], r.dockedSize[1]
	default:
		return 0, 0
	}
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

func trimEditStar(s string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), "*∗＊"))
}

func parseCaption(title string) Result {
	match := caption.FindStringSubmatch(strings.TrimSpace(title))
	if match == nil {
		return Result{}
	}
	name := trimEditStar(match[1])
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

// The permissive name and canvas patterns tolerate bad digits. Neither
// supplies the dimensions shown on Discord.
var recognized = regexp.MustCompile(`(?i)^(.+?)\s*\(\s*[0-9]{1,6}\s*[x×]\s*[[:alnum:]]{1,8}\s*px\s*[^()]{1,40}%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

// Allow an anchored reading when OCR drops the height or "px" token but keeps
// the opening "(<width> x ... dpi <zoom>%) - CLIP STUDIO PAINT" structure.
var recognizedPartial = regexp.MustCompile(`(?i)^(.+?)\s+\(\s*[0-9]{1,6}\s*[x×]\s*(?:[[:alnum:]]{1,8}\s*)?[[:alnum:].,]{1,10}\s*dpi\s*[0-9][0-9.,]{0,7}\s*%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

// When another scale already anchored the name and dimension block, allow a
// scale that dropped the dimension block to corroborate the exact name as long
// as the DPI, zoom, and Paint suffix remain intact.
var recognizedCorroborate = regexp.MustCompile(`(?i)^(.+?)\s+[[:alnum:].,]{1,10}\s*dpi\s*[0-9][0-9.,]{0,7}\s*%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

// Windows OCR can drop everything through the width, or read the opening
// parenthesis as a digit. Require Paint's pixel, DPI and zoom fields before
// accepting a nameless reading. Never extract their values for display.
var canvasSuffix = regexp.MustCompile(`(?i)[x×]\s*[[:alnum:]]{1,8}\s*px\s*[[:alnum:].,]{1,10}\s*dpi\s*[0-9][0-9.,]{0,7}\s*%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

// The opening parenthesis matters: Windows can mistake it for a leading 1.
// Do not repair misread digits. Require two exact size pairs and reject any
// conflicting numeric pair, even if two other readings agree.
var sizePair = regexp.MustCompile(`(?i)^\(\s*([1-9][0-9]{0,5})\s*[x×]\s*([1-9][0-9]{0,5})\s*px`)
var sizeTail = regexp.MustCompile(`(?i)^\s*[0-9]+(?:[.,][0-9]+)?\s*dpi\s*[0-9]+(?:[.,][0-9]+)?\s*%\s*\)\s*[-–—]\s*CLIP STUDIO PAINT(?: PRO| EX)?$`)

func agreedSize(lines []string) [2]int {
	var size [2]int
	matches := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// A name itself can contain parentheses or a size.
		start := strings.LastIndexByte(line, '(')
		if start < 0 {
			continue
		}
		line = line[start:]
		m := sizePair.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		if size[0] != 0 && size != [2]int{w, h} {
			return [2]int{}
		}
		size = [2]int{w, h}
		if sizeTail.MatchString(line[len(m[0]):]) {
			matches++
		}
	}
	if matches < 2 {
		return [2]int{}
	}
	return size
}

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
	anchored, corroborated, layouts := 0, 0, 0
	conflict := false
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if canvasSuffix.MatchString(line) {
			layouts++
		}
		isAnchored := true
		m := recognized.FindStringSubmatch(line)
		if m == nil {
			m = recognizedPartial.FindStringSubmatch(line)
		}
		if m == nil {
			isAnchored = false
			m = recognizedCorroborate.FindStringSubmatch(line)
			if m != nil {
				prefix := trimEditStar(m[1])
				if strings.Count(prefix, "(") != strings.Count(prefix, ")") {
					continue
				}
			}
		}
		if m == nil {
			continue
		}
		candidate := trimEditStar(m[1])
		if !ValidLabel(candidate) || ((anchored+corroborated) > 0 && candidate != name) {
			conflict = true
			continue
		}
		name = candidate
		if isAnchored {
			anchored++
		} else {
			corroborated++
		}
	}
	if anchored >= 1 && anchored+corroborated >= 2 && !conflict {
		return Result{Name: name, Source: "ocr", dockedSize: agreedSize(parts)}
	}
	if layouts >= 2 {
		return Result{CanvasOnly: true, Source: "ocr", dockedSize: agreedSize(parts)}
	}
	return Result{}
}
