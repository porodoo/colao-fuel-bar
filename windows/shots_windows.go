// KimXangCoLao.exe -shots <thư mục>: vẽ mọi màn hình bằng số liệu mẫu ra ảnh PNG,
// rồi mở bảng thật và chụp màn hình. GitHub Actions chạy cái này để xem app trên Windows thật.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

func shots(dir string) (code int) {
	os.MkdirAll(dir, 0o755)
	log, err := os.Create(filepath.Join(dir, "log.txt"))
	if err != nil {
		return 1
	}
	defer log.Close()
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(log, "LỖI: %v\n", r)
			code = 1
		}
	}()
	for _, s := range samples() {
		v := s.v
		d, hits := draw(&v, 1.5)
		if err := d.save(filepath.Join(dir, s.name+".png")); err != nil {
			panic(err)
		}
		fmt.Fprintf(log, "%s: %dx%d, %d nút\n", s.name, d.w, d.h, len(hits))
		if limit := int(v.MaxH*1.5) + 1; v.MaxH > 0 && d.h > limit {
			panic(fmt.Sprintf("%s cao %d, chỉ có chỗ cho %d", s.name, d.h, limit))
		}
		d.free()
	}

	for _, s := range pinSamples() {
		v := s.v
		for _, scale := range []float64{1, 1.5} {
			d, _ := drawPin(&v, s.bar, scale == 1, scale)
			if err := d.save(filepath.Join(dir, fmt.Sprintf("%s-%.0f.png", s.name, scale*100))); err != nil {
				panic(err)
			}
			d.free()
		}
	}

	// các icon, phóng to 4 lần để soi
	sheet := newDIB(1010, 420)
	for i := range sheet.px {
		sheet.px[i] = 0xFF2B3036
	}
	big := func(c *canvas, x, y int) {
		for i, p := range c.px {
			for k := 0; k < 16; k++ {
				sheet.blend(x+i%c.w*4+k%4, y+i/c.w*4+k/4, p, float64(p>>24)/255)
			}
		}
	}
	y := 10
	for _, size := range []int{16, 20, 24, 32} {
		x := 10
		for _, b := range []struct {
			s string
			l int
		}{{"6", 0}, {"64", 0}, {"82", 1}, {"99", 2}, {"100", 2}, {"–", -1}} {
			big(badge(b.s, b.l, size), x, y)
			x += size*4 + 12
		}
		big(gauge(size), x, y)
		y += size*4 + 8
	}
	if err := sheet.save(filepath.Join(dir, "icon.png")); err != nil {
		panic(err)
	}
	sheet.free()

	// app thật, với một Claude Code giả
	tmp, err := os.MkdirTemp("", "kxcl")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	eng := newEngine(tmp, filepath.Join(tmp, "data"))
	eng.find = func() []string { return []string{"claude"} }
	when := time.Now().Add(90 * time.Minute).Format("Jan 2, 3:04pm")
	eng.run = func(string, time.Duration, ...string) (string, string, error) {
		return "Current session: 82% used · resets " + when + "\nCurrent week (all models): 71% used · resets " + when, "", nil
	}
	a := newApp(eng)
	if err := a.window(); err != nil {
		panic(err)
	}
	fmt.Fprintf(log, "icon cạnh đồng hồ: %v\n", a.tray(""))
	a.show()
	go a.worker()
	grab := func(name string) {
		pump(300 * time.Millisecond)
		w, _, _ := pGetSystemMetrics.Call(0)
		h, _, _ := pGetSystemMetrics.Call(1)
		d := newDIB(int(w), int(h))
		dc, _, _ := pGetDC.Call(0)
		ok, _, _ := pBitBlt.Call(d.dc, 0, 0, w, h, dc, 0, 0, 0xCC0020|0x40000000)
		pReleaseDC.Call(0, dc)
		pGdiFlush.Call()
		icon := a.anchor()
		var win rect
		pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&win)))
		fmt.Fprintf(log, "%s: màn hình %dx%d, chụp được %v, bảng đang mở %v, phóng %.2f, icon ở %v, bảng ở %v\n", name, w, h, ok != 0, a.visible, a.scale, icon, win)
		if err := d.save(filepath.Join(dir, name)); err != nil {
			panic(err)
		}
		d.free()
	}
	start, step := time.Now(), 0
	pSetTimer.Call(a.hwnd, 2, 250, 0) // để vòng lặp dưới luôn có việc
	for m := new(message); dispatch(m); {
		switch t := time.Since(start); {
		case step == 0 && t > 4*time.Second:
			step = 1
			grab("man-hinh-1.png")
			a.click("en")
			a.click("refresh")
		case step == 1 && t > 8*time.Second:
			step = 2
			v := a.snapshot()
			s, l := v.badge()
			fmt.Fprintf(log, "số đọc được: %s\n", strings.ReplaceAll(v.tip(), "\n", " / "))
			if s != "82" || l != 1 || v.Lang != "en" || v.Asking || readText(eng.path("lang")) != "en" {
				fmt.Fprintf(log, "SAI: icon %s %d, ngôn ngữ %s, đang hỏi %v\n", s, l, v.Lang, v.Asking)
				code = 1
			}
			grab("man-hinh-2.png")
			for _, bad := range a.tryPin(grab, log) {
				fmt.Fprintln(log, "SAI:", bad)
				code = 1
			}
			a.click("quit")
		}
	}
	if step != 2 {
		panic("app tự thoát giữa chừng")
	}
	return code
}

// pump cho Windows xử lý hết việc đang chờ, để hình chụp là hình đã vẽ xong.
func pump(d time.Duration) {
	for end, m := time.Now().Add(d), new(message); time.Now().Before(end) && dispatch(m); {
	}
}

// tryPin ghim thật, kéo thật bằng chuột của máy, rồi trả về những chỗ sai.
func (a *app) tryPin(grab func(string), log *os.File) (bad []string) {
	p := &a.pin
	want := func(ok bool, what string) {
		if !ok {
			bad = append(bad, fmt.Sprintf("%s (ô ở %v, thanh %d, đang hiện %v, bảng mở %v)", what, p.at, p.bar, p.shown, a.visible))
		}
	}
	seen := func(h uintptr) bool { v, _, _ := pIsWindowVisible.Call(h); return v != 0 }
	mouse := func(x, y int, msg uintptr) { // đưa chuột tới điểm (x, y) của màn hình rồi gửi thẳng cho ô ghim
		pSetCursorPos.Call(i32(x), i32(y))
		var r rect
		pGetWindowRect.Call(p.hwnd, uintptr(unsafe.Pointer(&r)))
		pSendMessage.Call(p.hwnd, msg, 0, uintptr(uint16(int16(y-int(r.t))))<<16|uintptr(uint16(int16(x-int(r.l)))))
	}
	a.click("pin")
	want(seen(p.hwnd) && !seen(a.hwnd) && p.st.On, "bấm ghim thì bảng thu thành ô")
	grab("ghim-1.png")
	var c point
	pSetCursorPos.Call(300, 200)
	if pGetCursorPos.Call(uintptr(unsafe.Pointer(&c))); c != (point{300, 200}) {
		fmt.Fprintln(log, "ghim: máy này không cho điều khiển chuột, bỏ qua phần kéo thả", c)
		return bad
	}
	first, cx, cy := p.at, (p.at.l+p.at.r)/2, (p.at.t+p.at.b)/2
	mouse(cx, cy, 0x200)
	want(p.bar == barTop && p.at == first, "rê chuột thì hiện thanh, số đứng yên")
	grab("ghim-2.png")
	mouse(cx, cy, 0x201)
	mouse(cx-60, cy-60, 0x200)
	mouse(200, 160, 0x200)
	mouse(200, 160, 0x202)
	var st pinState
	loadJSON(a.eng.path("ghim.json"), &st)
	want(p.at.l == first.l+200-cx && p.at.t == first.t+160-cy && st == pinState{true, true, p.at.l, p.at.t} && !a.visible, "kéo tới chỗ mới và lưu lại")
	grab("ghim-3.png")
	spot := p.at
	mouse(200, 160, 0x201)
	mouse(200, 160, 0x202)
	var r rect
	pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	want(seen(a.hwnd) && !seen(p.hwnd) && int(r.l) == spot.l && int(r.t) == spot.t, "bấm vào thì bung ra bảng ngay chỗ đó")
	grab("ghim-4.png")
	a.hide()
	want(seen(p.hwnd) && p.at == spot, "tắt bảng thì ô ghim về chỗ cũ")
	a.click("pin")
	want(!seen(p.hwnd) && !p.st.On, "bỏ ghim")
	fmt.Fprintf(log, "ghim: phóng %.2f, tự kẻ viền %v, %d lỗi\n", p.scale, p.edge, len(bad))
	return bad
}
