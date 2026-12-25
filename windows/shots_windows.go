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
			a.click("quit")
		}
	}
	if step != 2 {
		panic("app tự thoát giữa chừng")
	}
	return code
}
