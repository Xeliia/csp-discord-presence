package document

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestEditStar(t *testing.T) {
	star := []string{"..#..", "#####", ".###.", ".#.#."}
	narrow := []string{".#..", "####", ".#..", "#.#."}
	ct11 := []string{"..#..", "#####", ".###.", ".###."}
	ct13 := []string{"..##.", "#####", ".###.", ".####"}
	ct14 := []string{"..##..", "######", "..##..", ".####.", ".####."}
	ct15 := []string{"..##..", "..##..", "######", "..###.", ".####.", ".##.#."}
	cspWide := []string{"..##..", "######", "..##..", ".#..#."}
	for _, tc := range []struct {
		name            string
		glyph           []string
		gap             int
		duplicate, want bool
	}{
		{"raised star", star, 4, false, true},
		{"left center stem", narrow, 4, false, true},
		{"right center stem", []string{"..#.", "####", "..#.", ".#.#"}, 4, false, true},
		{"cleartype 11px", ct11, 4, false, true},
		{"cleartype 13px", ct13, 4, false, true},
		{"cleartype 14px", ct14, 4, false, true},
		{"cleartype 15px", ct15, 4, false, true},
		{"csp dark wide fork", cspWide, 4, false, true},
		{"misaligned fork", []string{".#..", "####", ".#..", ".#.#"}, 4, false, false},
		{"narrow inside word", narrow, 1, false, false},
		{"ambiguous narrow stars", narrow, 4, true, false},
		{"inside word", star, 1, false, false},
		{"ambiguous", star, 4, true, false},
		{"apostrophe", []string{".##..", ".##..", ".#..."}, 4, false, false},
		{"degree", []string{".###.", "#...#", "#...#", ".###."}, 4, false, false},
	} {
		end := 20 + len(tc.glyph[0])
		left, right := editStar(0, 240, 0, 12, func(x, y int) bool {
			if x == 0 || x == end+tc.gap || x == 239 {
				return true
			}
			if tc.duplicate && x >= 60 {
				x -= 40
			}
			return x >= 20 && x < end && y < len(tc.glyph) && tc.glyph[y][x-20] == '#'
		})
		if tc.want && (left != 20 || right != end) || !tc.want && (left != 0 || right != 0) {
			t.Error(tc.name, left, right)
		}
	}
}

func TestOCRBackoff(t *testing.T) {
	var r TitleReader
	start := time.Now()
	key := [32]byte{1}
	for _, s := range []int{0, 5, 15, 35, 75, 135} {
		now := start.Add(time.Duration(s) * time.Second)
		if s > 0 && r.allow(key, now.Add(-time.Millisecond)) {
			t.Fatal("early retry", s)
		}
		if !r.allow(key, now) {
			t.Fatal("missing retry", s)
		}
	}
	if !r.allow([32]byte{2}, start.Add(140*time.Second)) || r.backoff != 5*time.Second {
		t.Fatal("new strip was throttled")
	}
}

func TestOCRClearCooldownAfterSuccess(t *testing.T) {
	var r TitleReader
	start := time.Now()
	if !r.allow([32]byte{1}, start) {
		t.Fatal("initial read blocked")
	}
	// Simulate TitleReader.Read resetting cooldown fields after a valid read.
	r.next = time.Time{}
	r.backoff = 0
	r.retryAt = time.Time{}
	if !r.allow([32]byte{2}, start.Add(100*time.Millisecond)) {
		t.Fatal("valid read left 5s blackout blocking next title change")
	}
	if r.allow([32]byte{2}, start.Add(2*time.Second)) {
		t.Fatal("unreadable retry should still be backed off")
	}
}

func TestClearTypeUnsavedTitleOCR(t *testing.T) {
	defer CloseOCRWorker()
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	ps := filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe")
	const title = "new-year-2027(20-12-26)* (2160 x 3840px 600dpi 27.0%) - CLIP STUDIO PAINT PRO"
	const wantName = "new-year-2027(20-12-26)"

	for _, fs := range []int{12, 13, 14, 15} {
		h := fs * 2
		script := fmt.Sprintf(`
Add-Type -AssemblyName System.Drawing
$h=%d
$bitmap=[Drawing.Bitmap]::new(1100,$h)
$g=[Drawing.Graphics]::FromImage($bitmap)
$g.Clear([Drawing.Color]::FromArgb(56,56,56))
$g.TextRenderingHint=[Drawing.Text.TextRenderingHint]::ClearTypeGridFit
$font=[Drawing.Font]::new("Segoe UI", [single]%d, [Drawing.GraphicsUnit]::Pixel)
$brush=[Drawing.SolidBrush]::new([Drawing.Color]::FromArgb(167,167,167))
$g.DrawString("%s", $font, $brush, 30, 2)
$brush.Dispose()
$g.Dispose()
$bits=$bitmap.LockBits([Drawing.Rectangle]::new(0,0,1100,$h),[Drawing.Imaging.ImageLockMode]::ReadOnly,[Drawing.Imaging.PixelFormat]::Format32bppArgb)
$bytes=[byte[]]::new(1100*$h*4)
[Runtime.InteropServices.Marshal]::Copy($bits.Scan0,$bytes,0,$bytes.Length)
$bitmap.UnlockBits($bits)
$bitmap.Dispose()
[Console]::OpenStandardOutput().Write($bytes,0,$bytes.Length)
`, h, fs, title)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-Command", script)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		raw, err := cmd.Output()
		cancel()
		if err != nil || len(raw) != 1100*h*4 {
			t.Fatalf("fs=%d render failed: err=%v len=%d", fs, err, len(raw))
		}
		strip := enlarge(raw, 1100, h)
		if len(strip) == 0 {
			t.Fatalf("fs=%d empty enlarged strip", fs)
		}
		result := recognize(strip)
		got := parseRecognized(result)
		w, hh := got.Dimensions(true)
		if (w != 0 || hh != 0) && (w != 2160 || hh != 3840) {
			t.Fatalf("fs=%d incorrect dims=%dx%d (raw=%q)", fs, w, hh, result)
		}
		if got.Name != wantName {
			t.Fatalf("fs=%d got name=%q (raw=%q), want %q", fs, got.Name, result, wantName)
		}
	}
}

// Run explicitly with -bench BenchmarkSyntheticOCR -benchtime=1x.
// The fixtures are rendered in memory. This never reads a real window.
func BenchmarkSyntheticOCR(b *testing.B) {
	defer CloseOCRWorker()
	for _, tc := range []struct {
		height, fontSize int
		ink, paper       string
		title, name      string
	}{
		{24, 15, "White", "Black", "Probe (2160 x 3840px 600dpi 34.7%) - CLIP STUDIO PAINT PRO", "Probe"},
		{36, 22, "Black", "White", "Probe (2160 x 3840px 600dpi 34.7%) - CLIP STUDIO PAINT PRO", "Probe"},
		{22, 12, "White", "DarkSlateGray", "Study-final(01-02-03)* (3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO", "Study-final(01-02-03)"},
		{22, 12, "White", "DarkSlateGray", "Study-final(01-02-03) (3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO", "Study-final(01-02-03)"},
		{22, 12, "White", "DarkSlateGray", "abc-hhhhh(03-12-25)* (3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO", "abc-hhhhh(03-12-25)"},
	} {
		b.Run(fmt.Sprintf("%dpx", tc.height), func(b *testing.B) {
			sys, err := windows.GetSystemDirectory()
			if err != nil {
				b.Fatal(err)
			}
			script := fmt.Sprintf(`
Add-Type -AssemblyName System.Drawing
$h=%d
$bitmap=[Drawing.Bitmap]::new(960,$h)
$g=[Drawing.Graphics]::FromImage($bitmap)
$g.Clear([Drawing.Color]::%s)
$g.TextRenderingHint=[Drawing.Text.TextRenderingHint]::AntiAliasGridFit
$font=[Drawing.Font]::new("Segoe UI", [single]%d, [Drawing.GraphicsUnit]::Pixel)
$g.DrawString("%s", $font, [Drawing.Brushes]::%s, 30, 0)
$g.Dispose()
$bits=$bitmap.LockBits([Drawing.Rectangle]::new(0,0,960,$h),[Drawing.Imaging.ImageLockMode]::ReadOnly,[Drawing.Imaging.PixelFormat]::Format32bppArgb)
$bytes=[byte[]]::new(960*$h*4)
[Runtime.InteropServices.Marshal]::Copy($bits.Scan0,$bytes,0,$bytes.Length)
$bitmap.UnlockBits($bits)
[Console]::OpenStandardOutput().Write($bytes,0,$bytes.Length)
`, tc.height, tc.paper, tc.fontSize, tc.title, tc.ink)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			raw, err := cmd.Output()
			if err != nil || len(raw) != 960*tc.height*4 {
				b.Fatal(err, len(raw))
			}
			strip := enlarge(raw, 960, tc.height)
			if len(strip) == 0 {
				b.Fatal("empty synthetic title")
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result := recognize(strip)
				got := parseRecognized(result)
				w, h := got.Dimensions(true)
				b.Logf("Name present: %t, cross-checked size: %d x %d", got.Name != "", w, h)
				want := parseCaption(tc.title)
				if (w != 0 || h != 0) && (w != want.Width || h != want.Height) {
					b.Fatalf("incorrect size from synthetic OCR %q", result)
				}
				if got.Name != tc.name || got.Width != 0 || got.Height != 0 {
					b.Fatalf("unconfirmed synthetic OCR output %q", result)
				}
			}
		})
	}
}
