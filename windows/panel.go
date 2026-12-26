// Bảng hiện khi bấm icon: tính vị trí từng ô, chữ, nút. Chưa vẽ gì ở đây,
// nên xem thử được trên mọi máy: PREVIEW=preview.html go test .
package main

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

const panelW = 340.0

type op struct {
	text       bool
	x, y, w, h float64
	r          float64 // bo góc
	col        uint32  // 0xRRGGBB
	s          string
	size       float64
	weight     int
	align      int // 0 trái, 1 giữa, 2 phải
	wrap       bool
	icon       string // "pin", "pinned" hoặc "x"
}

type hit struct {
	id         string
	x, y, w, h float64
}

type view struct {
	Lang    string
	Dark    bool
	Now     float64
	Loaded  bool
	Five    *window
	Week    *window
	Note    string
	Waiting bool
	Busy    string  // đang chờ người dùng: "install" hoặc "login"
	Asking  bool    // vừa bấm Làm mới, chưa có câu trả lời
	MaxH    float64 // chỗ trống trên màn hình, 0 là không giới hạn
	Tok     tokens
	Span    string
	Hot     string // ô đang trỏ chuột vào
	Pinned  bool   // đang ghim lên màn hình
}

type palette struct{ bg, text, sec, track, cell, line, btn, hot, blue, orange, red, note, warn, bad, pin uint32 }

func (v *view) pal() palette {
	if v.Dark {
		return palette{0x202124, 0xF1F1F2, 0xA2A5AB, 0x393B40, 0x292B2F, 0x3A3C41, 0x35373C, 0x44474D, 0x3478F6, 0xF1A24C, 0xE5484D, 0xF1A24C, 0xFFB938, 0xFF6B63, 0x8AB4FF}
	}
	return palette{0xF9F9FA, 0x1B1B1D, 0x6B6E75, 0xDFE0E4, 0xECEDF0, 0xE0E1E5, 0xE7E8EB, 0xD9DBDF, 0x2F6FED, 0xE08A1E, 0xD93A3F, 0xB45F06, 0xC77700, 0xD93A3F, 0x2F6FED}
}

func (v *view) t(vi, en string) string {
	if v.Lang == "vi" {
		return vi
	}
	return en
}

// ---------- định dạng ----------

func short(n int64) string {
	f := float64(n)
	switch {
	case f >= 1e9:
		return fmt.Sprintf("%.1fB", f/1e9)
	case f >= 1e6:
		return fmt.Sprintf("%.1fM", f/1e6)
	case f >= 1e3:
		return fmt.Sprintf("%.0fK", f/1e3)
	}
	return strconv.FormatInt(n, 10)
}

func (v *view) remaining(at float64) string {
	m := int(math.Max(0, math.Ceil((at-v.Now)/60)))
	d, h, min := m/1440, m%1440/60, m%60
	switch {
	case d > 0:
		return v.t(fmt.Sprintf("%d ngày %d giờ", d, h), fmt.Sprintf("%dd %dh", d, h))
	case h > 0:
		return v.t(fmt.Sprintf("%d giờ %d phút", h, min), fmt.Sprintf("%dh %dm", h, min))
	}
	return v.t(fmt.Sprintf("%d phút", min), fmt.Sprintf("%dm", min))
}

func (v *view) ago(at float64) string {
	m := int((v.Now - at) / 60)
	switch {
	case m < 1:
		return v.t("vừa xong", "just now")
	case m < 60:
		return v.t(fmt.Sprintf("%d phút trước", m), fmt.Sprintf("%dm ago", m))
	case m < 1440:
		return v.t(fmt.Sprintf("%d giờ trước", m/60), fmt.Sprintf("%dh ago", m/60))
	}
	return v.t(fmt.Sprintf("%d ngày trước", m/1440), fmt.Sprintf("%dd ago", m/1440))
}

var viDays = [...]string{"Chủ Nhật", "Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy"}

func (v *view) clock(at float64) string {
	t, now := time.Unix(int64(at), 0), time.Unix(int64(v.Now), 0)
	if dayNumber(t) == dayNumber(now) {
		return t.Format("15:04")
	}
	return v.t(t.Format("15:04 ")+viDays[t.Weekday()]+t.Format(" 02/01"), t.Format("15:04 Mon Jan 2"))
}

func (v *view) date(t time.Time) string { return v.t(t.Format("02/01"), t.Format("Jan 2")) }

func (v *view) alertText(name string, pct int, reset float64) string {
	t := time.Unix(int64(reset), 0)
	win := v.t("5 giờ", "5-hour")
	if name == "seven_day" {
		win = v.t("tuần", "weekly")
	}
	return v.t(fmt.Sprintf("Hạn mức %s đã dùng %d%%, reset lúc %s", win, pct, t.Format("15:04 02/01")),
		fmt.Sprintf("%d%% of your %s limit used, resets at %s", pct, win, t.Format("15:04, Jan 2")))
}

func level(pct float64) int {
	if pct >= 95 {
		return 2
	} else if pct >= 80 {
		return 1
	}
	return 0
}

// show: chữ, độ dài thanh và mức màu của một hạn mức. Chưa có số hoặc đã qua giờ reset thì là gạch ngang.
func (w *window) show(now float64) (pct string, frac float64, lvl int) {
	if w == nil || w.expired(now) {
		return "–", 0, 0
	}
	return strconv.Itoa(int(w.Pct)) + "%", w.Pct / 100, level(w.Pct)
}

// badge: số vẽ trên icon. Bình thường là phiên 5 giờ. Hạn mức tuần đã chạm 80%
// và cao hơn thì hiện số tuần, vì đó mới là cái sắp hết.
func (v *view) badge() (string, int) {
	five, week := v.Five, v.Week
	if five.expired(v.Now) {
		five = nil
	}
	if week.expired(v.Now) {
		week = nil
	}
	w := five
	if w == nil || (week != nil && week.Pct >= 80 && week.Pct > w.Pct) {
		w = week
	}
	if w == nil {
		return "–", -1
	}
	return strconv.Itoa(int(math.Min(w.Pct, 100))), level(w.Pct)
}

func (v *view) tip() string {
	const name = "Kim Xăng Cờ Lao"
	s := name
	for _, x := range []struct {
		name string
		w    *window
	}{{"5h", v.Five}, {v.t("tuần", "week"), v.Week}} {
		if x.w != nil && !x.w.expired(v.Now) {
			sep := " · "
			if s == name {
				sep = "\n"
			}
			s += sep + fmt.Sprintf("%s %d%%", x.name, int(x.w.Pct))
		}
	}
	if s == name && v.Loaded {
		switch v.Note {
		case "no_cli":
			s += "\n" + v.t("Máy chưa có Claude Code", "Claude Code isn't installed")
		case "login":
			s += "\n" + v.t("Chưa đăng nhập Claude", "Not signed in to Claude")
		default:
			s += "\n" + v.t("Chưa lấy được số", "No data yet")
		}
	}
	return s
}

// ---------- bố cục ----------

// measurer cho biết một đoạn chữ xuống dòng cao bao nhiêu.
type measurer func(s string, size float64, weight int, w float64) float64

type board struct {
	v       *view
	p       palette
	ops     []op
	hits    []hit
	y       float64
	measure measurer
}

const (
	left  = 16.0
	inner = panelW - 32
	right = panelW - 16
)

func (b *board) rect(x, y, w, h, r float64, col uint32) {
	b.ops = append(b.ops, op{x: x, y: y, w: w, h: h, r: r, col: col})
}

func (b *board) text(x, y, w, h float64, s string, size float64, weight int, col uint32, align int) {
	b.ops = append(b.ops, op{text: true, x: x, y: y, w: w, h: h, s: s, size: size, weight: weight, col: col, align: align})
}

func (b *board) para(s string, size float64, col uint32) {
	h := b.measure(s, size, 400, inner)
	b.ops = append(b.ops, op{text: true, x: left, y: b.y, w: inner, h: h, s: s, size: size, weight: 400, col: col, wrap: true})
	b.y += h
}

func (b *board) bar(x, y, w, frac float64, col uint32) {
	b.rect(x, y, w, 6, 3, b.p.track)
	if f := math.Min(math.Max(frac, 0), 1) * w; f >= 0.5 {
		b.rect(x, y, math.Max(f, 6), 6, 3, col)
	}
}

func (b *board) icon(kind string, x, y, size float64, col uint32) {
	b.ops = append(b.ops, op{icon: kind, x: x, y: y, w: size, h: size, col: col})
}

func (b *board) button(id, s string, x, y, w, h float64, main bool) {
	col, txt := b.p.btn, b.p.text
	if b.v.Hot == id {
		col = b.p.hot
	}
	if main {
		col, txt = b.p.blue, 0xFFFFFF
	}
	b.rect(x, y, w, h, 5, col)
	b.text(x, y, w, h, s, 12, 400, txt, 1)
	b.hits = append(b.hits, hit{id, x, y, w, h})
}

// chọn 1 trong nhiều ô
func (b *board) segments(ids, names []string, on string, x, y, w, h float64) {
	b.rect(x, y, w*float64(len(ids)), h, 5, b.p.btn)
	for i, id := range ids {
		cx, col := x+w*float64(i), b.p.text
		if id == on {
			b.rect(cx, y, w, h, 5, b.p.blue)
			col = 0xFFFFFF
		} else if b.v.Hot == id {
			b.rect(cx, y, w, h, 5, b.p.hot)
		}
		b.text(cx, y, w, h, names[i], 12, 400, col, 1)
		b.hits = append(b.hits, hit{id, cx, y, w, h})
	}
}

func (b *board) line() {
	b.y += 13
	b.rect(left, b.y, inner, 1, 0, b.p.line)
	b.y += 14
}

func (b *board) limit(name string, w *window) {
	v := b.v
	sub := v.t("Chưa lấy được số", "No data yet")
	pct, frac, lvl := w.show(v.Now)
	switch {
	case w == nil && !v.Loaded:
		sub = v.t("Đang lấy số…", "Loading…")
	case w == nil:
	case w.expired(v.Now):
		sub = v.t("Đã qua giờ reset, đang chờ số mới", "Past reset time, waiting for new data")
	case w.ResetsAt == nil:
		sub = v.t("Chưa bắt đầu chu kỳ mới", "New window hasn't started")
	default:
		sub = v.t(fmt.Sprintf("Reset lúc %s, còn %s", v.clock(*w.ResetsAt), v.remaining(*w.ResetsAt)),
			fmt.Sprintf("Resets at %s, %s left", v.clock(*w.ResetsAt), v.remaining(*w.ResetsAt)))
	}
	b.text(left, b.y, inner-60, 18, name, 13, 600, b.p.text, 0)
	b.text(right-60, b.y, 60, 18, pct, 13, 600, [...]uint32{b.p.text, b.p.warn, b.p.bad}[lvl], 2) // gần hết thì số cũng đổi màu
	b.bar(left, b.y+22, inner, frac, [...]uint32{b.p.blue, b.p.orange, b.p.red}[lvl])
	b.text(left, b.y+31, inner, 16, sub, 11, 400, b.p.sec, 0)
	b.y += 47
}

func (b *board) rows(title string, list []row, total int64) {
	b.text(left, b.y, inner, 18, title, 13, 600, b.p.text, 0)
	b.y += 20
	for _, r := range list {
		name := r.Name
		if r.More > 0 {
			name = b.v.t(fmt.Sprintf("Còn lại (%d)", r.More), fmt.Sprintf("Other (%d)", r.More))
		}
		b.text(left, b.y, 132, 20, name, 12, 400, b.p.text, 0)
		b.bar(left+140, b.y+7, 112, float64(r.N)/math.Max(float64(total), 1), b.p.blue)
		b.text(right-52, b.y, 52, 20, short(r.N), 12, 400, b.p.text, 2)
		b.y += 20
	}
}

// squeeze gộp phần cuối danh sách thành "Còn lại (n)" để còn tối đa max dòng.
// Chỉ đủ chỗ cho 1 dòng thì giữ cái lớn nhất, tổng đã có ở trên rồi.
func squeeze(list []row, max int) []row {
	if len(list) <= max {
		return list
	}
	if max == 1 {
		return list[:1]
	}
	rest := row{ID: "…"}
	for _, r := range list[max-1:] {
		rest.N += r.N
		if r.More > 0 {
			rest.More += r.More
		} else {
			rest.More++
		}
	}
	return append(list[:max-1:max-1], rest)
}

// layout xếp cả bảng. Màn hình thấp thì gộp bớt dòng, vẫn không vừa thì bỏ phần token,
// để hạn mức và các nút luôn nằm trong màn hình.
func layout(v *view, measure measurer) ([]op, []hit, float64) {
	for rows := topRows + 1; rows > 0; rows-- {
		if ops, hits, h := arrange(v, measure, rows); v.MaxH == 0 || h <= v.MaxH {
			return ops, hits, h
		}
	}
	short := *v
	short.Tok.Has = false
	return arrange(&short, measure, 1)
}

func arrange(v *view, measure measurer, rows int) ([]op, []hit, float64) {
	b := &board{v: v, p: v.pal(), y: 14, measure: measure}
	b.text(left, b.y, 180, 20, "Kim Xăng Cờ Lao", 14, 700, b.p.text, 0)
	last := 0.0
	for _, w := range []*window{v.Five, v.Week} {
		if w != nil {
			last = math.Max(last, w.At)
		}
	}
	if last > 0 {
		b.text(right-172, b.y, 140, 20, v.t("Hạn mức: ", "Limits: ")+v.ago(last), 11, 400, b.p.sec, 2)
	}
	kind, col := "pin", b.p.text
	if v.Pinned {
		kind, col = "pinned", b.p.pin
	}
	if v.Hot == "pin" {
		b.rect(right-24, b.y-3, 26, 26, 5, b.p.hot)
	} else if v.Pinned {
		b.rect(right-24, b.y-3, 26, 26, 5, b.p.btn)
	}
	b.icon(kind, right-19, b.y+2, 16, col)
	b.hits = append(b.hits, hit{"pin", right - 24, b.y - 3, 26, 26})
	b.y += 30

	have := v.Five != nil || v.Week != nil
	msg, btn, id, again := "", "", "", false
	switch {
	case v.Busy == "install":
		msg = v.t("Làm theo phần Windows PowerShell trong trang vừa mở. Cài xong app tự nhận.",
			"Follow the Windows PowerShell steps on the page that just opened. The app notices when it's installed.")
		btn, id, again = v.t("Mở lại trang hướng dẫn", "Open the page again"), "install", true
	case v.Busy == "login":
		msg = v.t("Đang chờ bạn đăng nhập Claude trên trình duyệt…", "Waiting for you to sign in to Claude in your browser…")
		btn, id, again = v.t("Mở lại trang đăng nhập", "Open sign-in again"), "login", true
	case v.Note == "no_cli":
		msg = v.t("App đọc hạn mức qua Claude Code, mà máy này chưa có. Bạn không cần dùng tới nó, chỉ cần cài sẵn.\n\nCần gói Claude trả phí. Gói Free không xem được hạn mức.",
			"The app reads your limits through Claude Code, which isn't on this PC. You don't have to use it, it just needs to be installed.\n\nYou need a paid Claude plan. The Free plan doesn't show these limits.")
		btn, id = v.t("Xem cách cài Claude Code", "How to install Claude Code"), "install"
	case v.Note == "login":
		msg = v.t("Chưa đăng nhập Claude. Bấm nút dưới, trình duyệt sẽ mở để bạn đăng nhập. Chỉ cần làm một lần.\n\nCần gói Claude trả phí. Gói Free không xem được hạn mức.",
			"You're not signed in to Claude. Click below and sign in with your browser. You only do this once.\n\nYou need a paid Claude plan. The Free plan doesn't show these limits.")
		btn, id = v.t("Đăng nhập Claude", "Sign in to Claude"), "login"
	case v.Note == "no_data":
		msg = v.t("Tài khoản đang đăng nhập không có hạn mức để đọc. Gói Free và API key không có số này.\n\nĐăng nhập tài khoản khác thì Claude Code trên máy cũng đổi theo.",
			"The signed-in account has no limits to read. The Free plan and API keys don't have them.\n\nIf you switch accounts, Claude Code on this PC switches too.")
		btn, id = v.t("Đăng nhập tài khoản khác", "Use another account"), "login"
	case v.Note == "failed":
		msg = v.t("Gọi Claude Code bị lỗi hoặc quá lâu. App sẽ tự thử lại.", "Claude Code failed or took too long. The app will try again.")
	case v.Waiting:
		msg = v.t("Claude Code chưa có số mới hơn. App đang tự hỏi lại mỗi phút.", "Claude Code has no newer numbers yet. Checking again every minute.")
	}
	if msg != "" {
		size, col := 11.0, b.p.sec
		if !have {
			size, col = 12.5, b.p.text
		} else if v.Note != "" {
			col = b.p.note
		}
		b.para(msg, size, col)
		b.y += 12
		if btn != "" {
			b.button(id, btn, left, b.y, inner, 30, !again)
			b.y += 42
		}
	}
	if have || msg == "" {
		// gói Ultra không có hạn mức 5 giờ: có số tuần mà không có số này thì ẩn dòng này
		if v.Five != nil || v.Week == nil {
			b.limit(v.t("Phiên 5 giờ", "5-hour session"), v.Five)
			b.y += 12
		}
		b.limit(v.t("Tuần", "Week"), v.Week)
	}

	if v.Tok.Has { // không xài Claude Code thì ẩn cả phần token
		b.line()
		most := int64(1)
		for _, d := range v.Tok.Days {
			if d.N > most {
				most = d.N
			}
		}
		detail := ""
		cw := (inner - 13*4) / 14
		for i, d := range v.Tok.Days {
			x, y := left+float64(i)*(cw+4), b.y+23
			id := "d" + strconv.Itoa(i)
			b.rect(x, y, cw, 56, 2, b.p.cell)
			if d.N > 0 {
				h := math.Max(2, 56*float64(d.N)/float64(most))
				b.rect(x, y+56-h, cw, h, 2, b.p.blue)
			}
			if v.Hot == id {
				detail = v.date(d.T) + ": " + v.t(short(d.N)+" token, đọc cache "+short(d.C), short(d.N)+" tokens, "+short(d.C)+" cache reads")
			}
			b.hits = append(b.hits, hit{id, x - 2, y, cw + 4, 56})
		}
		b.text(left, b.y, 200, 18, v.t("Token Claude Code, 14 ngày", "Claude Code tokens, 14 days"), 13, 600, b.p.text, 0)
		b.text(right-140, b.y, 140, 18, v.t("cao nhất ", "peak ")+short(most), 11, 400, b.p.sec, 2)
		b.y += 82
		if detail != "" {
			b.text(left, b.y, inner, 16, detail, 11, 400, b.p.text, 0)
		} else {
			b.text(left, b.y, 100, 16, v.date(v.Tok.Days[0].T), 11, 400, b.p.sec, 0)
			b.text(right-100, b.y, 100, 16, v.t("hôm nay", "today"), 11, 400, b.p.sec, 2)
		}
		b.y += 16
		b.line()
		b.segments([]string{"today", "week", "month"}, []string{v.t("Hôm nay", "Today"), v.t("7 ngày", "7 days"), v.t("30 ngày", "30 days")}, v.Span, left, b.y, 72, 25)
		b.y += 35
		s := v.Tok.Spans[v.Span]
		if s == nil || s.N == 0 {
			b.text(left, b.y, inner, 18, v.t("Chưa có token nào trong khoảng này.", "No tokens in this period."), 12, 400, b.p.sec, 0)
			b.y += 18
		} else {
			b.text(left, b.y, inner, 18, v.t(short(s.N)+" token, thêm "+short(s.C)+" đọc từ cache", short(s.N)+" tokens, plus "+short(s.C)+" read from cache"), 12, 400, b.p.sec, 0)
			b.y += 28
			b.rows("Project", squeeze(s.Projects, rows), s.N)
			b.y += 10
			b.rows("Model", squeeze(s.Models, rows), s.N)
		}
	}
	b.line()
	b.segments([]string{"vi", "en"}, []string{"VI", "EN"}, v.Lang, left, b.y, 36, 25)
	b.button("quit", v.t("Thoát", "Quit"), right-54, b.y, 54, 25, false)
	label := v.t("Làm mới", "Refresh")
	if v.Asking {
		label = v.t("Đang lấy…", "Checking…")
	}
	b.button("refresh", label, right-54-8-72, b.y, 72, 25, false)
	b.y += 25 + 14
	return b.ops, b.hits, b.y
}
