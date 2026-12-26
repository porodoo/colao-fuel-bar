package main

import (
	"fmt"
	"html"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

// guess ước lượng chiều cao đoạn chữ. Trên Windows thì đo thật.
func guess(s string, size float64, _ int, w float64) float64 {
	n := 0.0
	for _, l := range strings.Split(s, "\n") {
		n += math.Max(1, math.Ceil(float64(len([]rune(l)))*size*0.52/w))
	}
	return n * size * 1.36
}

func TestManHinhThap(t *testing.T) {
	v := samples()[0].v
	_, _, full := layout(&v, guess)
	for _, c := range []struct {
		max  float64
		tok  bool
		last string
	}{{0, true, "Còn lại (3)"}, {full, true, "Còn lại (3)"}, {full - 1, true, "Còn lại (4)"}, {648, true, "Còn lại (6)"}, {545, true, ""}, {300, false, ""}} {
		v.MaxH = c.max
		ops, hits, h := layout(&v, guess)
		if c.max > 0 && h > c.max {
			t.Errorf("cao %v, chỗ trống chỉ có %v", h, c.max)
		}
		last, tok, sum := "", false, hits[len(hits)-1].y+hits[len(hits)-1].h
		for _, o := range ops {
			if strings.HasPrefix(o.s, "Còn lại") {
				last = o.s
			}
			tok = tok || strings.HasPrefix(o.s, "Token")
		}
		if last != c.last || tok != c.tok || sum > h {
			t.Errorf("%v: %q %v, đúng ra %q %v", c.max, last, tok, c.last, c.tok)
		}
	}
}

// Các màn hình mẫu, cũng là các màn hình mà -shots vẽ trên Windows.
func TestXemThu(t *testing.T) {
	measure := guess
	out := `<body style="margin:20px;background:#5b7285;display:flex;flex-wrap:wrap;gap:20px;align-items:flex-start;font-family:'Segoe UI',Inter">`
	for i, s := range append(samples(), pinSamples()...) {
		v, width := s.v, panelW
		ops, hits, h := layout(&v, measure)
		if i >= len(samples()) {
			width = pinW
			ops, hits, h = pinLayout(&v, s.bar)
		}
		out += fmt.Sprintf(`<div><svg width="%.0f" height="%.0f" style="border-radius:8px"><rect width="100%%" height="100%%" fill="#%06x"/>`, width, h, v.pal().bg)
		for _, o := range ops {
			if o.y < 0 || o.x < 0 || o.x+o.w > width+0.01 || o.y+o.h > h+0.01 {
				t.Errorf("%s: tràn khung %+v", s.name, o)
			}
			switch {
			case o.icon != "":
				out += fmt.Sprintf(`<g transform="translate(%.1f %.1f) scale(%.3f)" stroke="#%06x" fill="none" stroke-width="1.3"><path d="%s"/></g>`, o.x, o.y, o.w/16, o.col,
					map[string]string{"x": "M4 4l8 8M12 4l-8 8", "pin": "M5.2 1.8h5.6M6.1 1.8v4L4 8.3v1.3h8V8.3L9.9 5.8v-4M8 9.6v4.8", "pinned": "M5.2 1.8h5.6M6.1 1.8v4L4 8.3v1.3h8V8.3L9.9 5.8v-4M8 9.6v4.8"}[o.icon])
			case !o.text:
				out += fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" fill="#%06x"/>`, o.x, o.y, o.w, o.h, o.r, o.col)
			case o.wrap:
				out += fmt.Sprintf(`<foreignObject x="%.1f" y="%.1f" width="%.1f" height="%.1f"><div style="font-size:%.1fpx;line-height:1.36;color:#%06x;white-space:pre-line">%s</div></foreignObject>`, o.x, o.y, o.w, o.h+4, o.size, o.col, html.EscapeString(o.s))
			default:
				x, a := o.x, "start"
				if o.align == 1 {
					x, a = o.x+o.w/2, "middle"
				} else if o.align == 2 {
					x, a = o.x+o.w, "end"
				}
				out += fmt.Sprintf(`<text x="%.1f" y="%.1f" font-size="%.1f" font-weight="%d" fill="#%06x" text-anchor="%s">%s</text>`, x, o.y+o.h/2+o.size*0.36, o.size, o.weight, o.col, a, html.EscapeString(o.s))
			}
		}
		for _, k := range hits {
			if k.x < 0 || k.x+k.w > panelW || k.y+k.h > h {
				t.Errorf("%s: nút tràn khung %+v", s.name, k)
			}
		}
		n, l := v.badge()
		out += fmt.Sprintf(`</svg><div style="color:#fff">%s · icon %s (%d) · %s</div></div>`, s.name, n, l, html.EscapeString(strings.ReplaceAll(v.tip(), "\n", " / ")))
	}
	if p := os.Getenv("PREVIEW"); p != "" {
		os.WriteFile(p, []byte("<meta charset=utf-8>"+out), 0o600)
	}
}

func TestMauSoPhanTram(t *testing.T) {
	for _, dark := range []bool{true, false} {
		for _, c := range []struct {
			pct, reset float64
			s          string
			lvl        int
		}{{64, 2000, "64%", 0}, {79.9, 2000, "79%", 0}, {80, 2000, "80%", 1}, {94.9, 2000, "94%", 1}, {95, 2000, "95%", 2}, {100, 2000, "100%", 2}, {99, 500, "–", 0}} {
			v := view{Lang: "vi", Dark: dark, Now: 1000, Loaded: true, Week: &window{Pct: c.pct, ResetsAt: &c.reset, At: 990}}
			p := v.pal()
			ops, _, _ := layout(&v, guess)
			n := 0
			for _, o := range ops {
				if o.s == c.s && o.align == 2 {
					if n++; o.col != [...]uint32{p.text, p.warn, p.bad}[c.lvl] {
						t.Errorf("%v%% nền tối %v: màu %06x", c.pct, dark, o.col)
					}
				}
			}
			if n != 1 {
				t.Errorf("%v%%: thấy %d số %q", c.pct, n, c.s)
			}
		}
	}
}

func TestSoTrenIcon(t *testing.T) {
	now := 1000.0
	w := func(pct, reset float64) *window { return &window{Pct: pct, ResetsAt: &reset} }
	for _, c := range []struct {
		five, week *window
		s          string
		l          int
	}{{w(6, 2000), w(99, 9000), "99", 2}, {w(34, 2000), w(51, 9000), "34", 0}, {w(82.6, 2000), w(81, 9000), "82", 1}, {w(100, 2000), w(76, 9000), "100", 2},
		{nil, w(7, 9000), "7", 0}, {w(50, 500), nil, "–", -1}, {nil, nil, "–", -1}} {
		v := view{Five: c.five, Week: c.week, Now: now, Lang: "vi"}
		if s, l := v.badge(); s != c.s || l != c.l {
			t.Errorf("%v %v: %s %d", c.five, c.week, s, l)
		}
	}
}

func TestChu(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Saigon")
	time.Local = loc
	v := view{Lang: "vi", Now: at("2026-12-25 14:33")}
	e := v
	e.Lang = "en"
	five, week := at("2026-12-25 19:20"), at("2026-12-30 08:00")
	for got, want := range map[string]string{
		v.clock(five) + v.remaining(five): "19:204 giờ 47 phút", v.clock(week) + v.remaining(week): "08:00 Thứ Tư 30/124 ngày 17 giờ",
		e.clock(week) + e.remaining(week): "08:00 Wed Dec 304d 17h", v.ago(v.Now - 250): "4 phút trước", e.ago(e.Now): "just now",
		v.alertText("seven_day", 95, week): "Hạn mức tuần đã dùng 95%, reset lúc 08:00 30/12", e.alertText("five_hour", 80, five): "80% of your 5-hour limit used, resets at 19:20, Dec 25",
		short(1299999): "1.3M", short(643000): "643K", short(19): "19"} {
		if got != want {
			t.Errorf("%q, đúng ra %q", got, want)
		}
	}
}
