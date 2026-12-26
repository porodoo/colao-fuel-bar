// Ô ghim: ô nhỏ luôn nổi trên màn hình, chỉ có % phiên 5 giờ, % tuần và giờ reset.
package main

const (
	pinW   = 236.0
	pinBar = 24.0   // thanh hiện khi rê chuột vào: chỗ nắm để kéo, nút bỏ ghim, nút tắt
	oldAge = 1200.0 // số cũ quá 20 phút thì ghi rõ
)

// Thanh nằm trên. Ô sát mép trên màn hình thì thanh nằm dưới, để hai dòng số luôn đứng yên.
const (
	barNone = iota
	barTop
	barBottom
)

// pinState lưu trong ghim.json. X, Y là góc trên trái của ô, không tính thanh.
type pinState struct {
	On  bool `json:"on"`
	Put bool `json:"put"` // đã từng kéo. Chưa kéo thì ô nằm ở góc cạnh đồng hồ
	X   int  `json:"x"`
	Y   int  `json:"y"`
}

type box struct{ l, t, r, b int }

func clamp(v, lo, hi int) int {
	if v > hi {
		v = hi
	}
	if v < lo {
		v = lo
	}
	return v
}

// fit đưa ô rộng w cao h vào trọn trong khung, xê dịch ít nhất có thể.
func fit(x, y, w, h int, in box) (int, int) {
	return clamp(x, in.l, in.r-w), clamp(y, in.t, in.b-h)
}

// beside tính chỗ cho bảng đầy đủ khi bung ra từ ô ghim: chung góc phía gần mép màn hình.
func beside(pin box, w, h int, work box) (int, int) {
	x, y := pin.l, pin.t
	if pin.l+pin.r > work.l+work.r {
		x = pin.r - w
	}
	if pin.t+pin.b > work.t+work.b {
		y = pin.b - h
	}
	return fit(x, y, w, h, work)
}

func (v *view) pinNote(w *window, first bool) string {
	switch {
	case w == nil && !v.Loaded:
		return v.t("Đang lấy số…", "Loading…")
	case w == nil:
		return v.t("Chưa lấy được số", "No data yet")
	case w.expired(v.Now):
		return v.t("Đang chờ số mới", "Waiting for new data")
	case first && v.Now-w.At > oldAge:
		return v.t("Số từ ", "Numbers from ") + v.ago(w.At)
	case w.ResetsAt == nil:
		return v.t("Chưa bắt đầu chu kỳ mới", "New window hasn't started")
	}
	return v.t("Reset ", "Resets ") + v.clock(*w.ResetsAt)
}

func pinLayout(v *view, bar int) ([]op, []hit, float64) {
	b := &board{v: v, p: v.pal()}
	if bar == barTop {
		b.y = pinBar
	}
	top := b.y
	if v.Five == nil && v.Week == nil {
		head, sub := v.t("Chưa có số", "No numbers yet"), v.t("Bấm vào đây để xem lý do", "Click here to see why")
		if !v.Loaded {
			head, sub = "Kim Xăng Cờ Lao", v.t("Đang lấy số…", "Loading…")
		}
		b.text(14, top+10, pinW-28, 18, head, 13, 600, b.p.text, 0)
		b.text(14, top+28, pinW-28, 16, sub, 11, 400, b.p.sec, 0)
		b.y += 54
	} else {
		first := true
		row := func(name string, w *window) {
			pct, frac, lvl := w.show(v.Now)
			b.text(14, b.y+12, 44, 18, name, 13, 600, b.p.text, 0)
			b.bar(58, b.y+18, 116, frac, [...]uint32{b.p.blue, b.p.orange, b.p.red}[lvl])
			b.text(176, b.y+12, 46, 18, pct, 14, 700, [...]uint32{b.p.text, b.p.warn, b.p.bad}[lvl], 2)
			b.text(58, b.y+29, pinW-66, 16, v.pinNote(w, first), 11, 400, b.p.sec, 0)
			b.y += 40
			first = false
		}
		if v.Five != nil || v.Week == nil { // gói Ultra không có hạn mức 5 giờ
			row(v.t("5 giờ", "5h"), v.Five)
		}
		row(v.t("Tuần", "Week"), v.Week)
		b.y += 12
	}
	if bar != barNone {
		y, edge := 0.0, pinBar-1
		if bar == barBottom {
			y, edge = b.y, b.y
			b.y += pinBar
		}
		b.rect(0, y, pinW, pinBar, 0, b.p.cell)
		b.rect(0, edge, pinW, 1, 0, b.p.line)
		for i := 0; i < 8; i++ {
			b.rect(pinW/2-12+float64(i%4)*7, y+8.5+float64(i/4)*4.5, 2.6, 2.6, 1.3, b.p.sec)
		}
		for _, k := range []struct {
			id, icon string
			x        float64
			col      uint32
		}{{"unpin", "pinned", pinW - 54, b.p.pin}, {"close", "x", pinW - 28, b.p.text}} {
			if v.Hot == k.id {
				b.rect(k.x, y+1, 26, pinBar-2, 4, b.p.hot)
			}
			b.icon(k.icon, k.x+6, y+5, 14, k.col)
			b.hits = append(b.hits, hit{k.id, k.x, y, 26, pinBar})
		}
	}
	return b.ops, b.hits, b.y
}
