package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBoCucOGhim(t *testing.T) {
	for _, s := range pinSamples() {
		v := s.v
		_, none, plain := pinLayout(&v, barNone)
		ops, hits, h := pinLayout(&v, s.bar)
		if len(none) != 0 || (s.bar == barNone) != (len(hits) == 0) {
			t.Errorf("%s: nút %v", s.name, hits)
		}
		if s.bar != barNone && h != plain+pinBar {
			t.Errorf("%s: cao %v, không có thanh thì cao %v", s.name, h, plain)
		}
		for _, o := range ops {
			if o.x < 0 || o.y < 0 || o.x+o.w > pinW+0.01 || o.y+o.h > h+0.01 {
				t.Errorf("%s: tràn khung %+v", s.name, o)
			}
			if wide := float64(len([]rune(o.s))) * o.size * 0.56; o.text && wide > o.w {
				t.Errorf("%s: %q dài khoảng %.0f, chỗ trống %.0f", s.name, o.s, wide, o.w)
			}
		}
	}
	words := func(v view) (out string) {
		ops, _, _ := pinLayout(&v, barNone)
		for _, o := range ops {
			if o.text {
				out += o.s + "|"
			}
		}
		return out
	}
	text := map[string]string{}
	for _, s := range pinSamples() {
		text[s.name] = words(s.v)
	}
	for name, want := range map[string]string{
		"ghim-toi":        "5 giờ|64%|Reset 16:50|Tuần|71%|Reset 08:00 Thứ Tư 30/12|",
		"ghim-sang-en":    "5h|100%|Resets 16:50|Week|71%|Resets 08:00 Wed Dec 30|",
		"ghim-so-cu":      "5 giờ|64%|Số từ 45 phút trước|Tuần|71%|Reset 08:00 Thứ Tư 30/12|",
		"ghim-ultra":      "Tuần|71%|Reset 08:00 Thứ Tư 30/12|",
		"ghim-chua-co-so": "Chưa có số|Bấm vào đây để xem lý do|",
		"ghim-dang-tai":   "Kim Xăng Cờ Lao|Đang lấy số…|",
	} {
		if got := text[name]; got != want {
			t.Errorf("%s: %q, đúng ra %q", name, got, want)
		}
	}
	// thanh hiện ra không làm hai dòng số nhúc nhích
	v := pinSamples()[0].v
	a, _, _ := pinLayout(&v, barNone)
	top, _, _ := pinLayout(&v, barTop)
	bottom, _, _ := pinLayout(&v, barBottom)
	for i, o := range a {
		if top[i].y-pinBar != o.y || bottom[i] != o {
			t.Errorf("dòng số bị xê dịch: %+v", o)
		}
	}
	// qua giờ reset thì không còn khoe số cũ
	v.Now = *v.Five.ResetsAt + 1
	if s := words(v); !strings.HasPrefix(s, "5 giờ|–|Đang chờ số mới|") {
		t.Errorf("qua giờ reset: %q", s)
	}
}

func TestChoDatOGhim(t *testing.T) {
	work := box{0, 0, 1920, 1032}
	left := box{-1280, 0, 0, 1024} // màn hình phụ nằm bên trái
	for _, c := range []struct {
		x, y int
		in   box
		X, Y int
	}{{500, 400, work, 500, 400}, {-50, -9, work, 0, 0}, {1900, 1000, work, 1684, 940}, {-1300, 2000, left, -1280, 932}, {2500, 100, work, 1684, 100}} {
		if x, y := fit(c.x, c.y, 236, 92, c.in); x != c.X || y != c.Y {
			t.Errorf("fit %v,%v: %v,%v", c.x, c.y, x, y)
		}
	}
	for _, c := range []struct {
		pin  box
		h    int
		X, Y int
	}{
		{box{1600, 40, 1836, 132}, 620, 1496, 40},   // góc trên phải: chung cạnh phải, cạnh trên
		{box{1600, 900, 1836, 992}, 620, 1496, 372}, // góc dưới phải
		{box{20, 40, 256, 132}, 620, 20, 40},        // góc trên trái
		{box{20, 900, 256, 992}, 620, 20, 372},
		{box{20, 500, 256, 592}, 1000, 20, 0}, // bảng cao gần bằng màn hình thì vẫn nằm trọn
	} {
		if x, y := beside(c.pin, 340, c.h, work); x != c.X || y != c.Y {
			t.Errorf("beside %v: %v,%v đúng ra %v,%v", c.pin, x, y, c.X, c.Y)
		}
	}
	var st pinState
	if json.Unmarshal([]byte(`{"on":true,"put":true,"x":-900,"y":12}`), &st); st != (pinState{true, true, -900, 12}) {
		t.Errorf("đọc ghim.json: %+v", st)
	}
}

func TestIconGhim(t *testing.T) {
	ink := func(kind string, size int) (n float64) {
		c := newCanvas(size, size)
		c.icon(kind, 0, 0, float64(size), 0xFFFFFF)
		for i, p := range c.px {
			n += float64(p>>24) / 255
			if x, y := i%size, i/size; p>>24 > 200 && (x == 0 || y == 0 || x == size-1) {
				t.Errorf("%s cỡ %d chạm mép", kind, size)
			}
		}
		return n / float64(size*size)
	}
	for _, size := range []int{14, 16, 21, 24, 32} {
		pin, pinned, x := ink("pin", size), ink("pinned", size), ink("x", size)
		if pin < 0.08 || pinned < pin+0.05 || x < 0.05 || pinned > 0.5 {
			t.Errorf("cỡ %d: nghiêng %.2f, tô kín %.2f, X %.2f", size, pin, pinned, x)
		}
	}
}
