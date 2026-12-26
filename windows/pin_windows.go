// Cửa sổ của ô ghim. Nó không bao giờ giành focus, nên bấm vào không làm gián đoạn chỗ đang gõ.
package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

const pinClass = "KimXangCoLaoGhim"

type pinWindow struct {
	hwnd  uintptr
	st    pinState
	at    box // chỗ đang nằm, không tính thanh
	scale float64
	shown bool
	edge  bool // Windows 10: tự kẻ viền
	over  bool // chuột đang ở trong ô
	bar   int
	hot   string
	hits  []hit

	down, moved bool
	press       string // bấm xuống ở nút nào
	from        point
	x0, y0      int
}

func hitAt(hits []hit, scale float64, lp uintptr) string {
	x, y := float64(int16(lp))/scale, float64(int16(lp>>16))/scale
	for _, h := range hits {
		if x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h {
			return h.id
		}
	}
	return ""
}

// monitorAt: khung làm việc (không tính taskbar) và độ phóng của màn hình chứa r, hoặc gần r nhất.
func monitorAt(r rect) (mi monitorInfo, work box, scale float64) {
	mon, _, _ := pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 2)
	mi.size = 40
	pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi)))
	var dx, dy uint32
	if pGetDpiForMonitor.Find() == nil {
		if hr, _, _ := pGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 {
			scale = float64(dx) / 96
		}
	}
	return mi, box{int(mi.work.l), int(mi.work.t), int(mi.work.r), int(mi.work.b)}, scale
}

func (b box) rect() rect { return rect{int32(b.l), int32(b.t), int32(b.r), int32(b.b)} }

func (a *app) pinWindow(inst, cursor uintptr) error {
	p, name := &a.pin, wstr(pinClass)
	wc := wndClass{size: 80, style: 0x20000, proc: syscall.NewCallback(a.pinProc), instance: inst, cursor: cursor, name: name}
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx ghim: %v", err)
	}
	// không hiện ở Alt+Tab, luôn nằm trên, bấm vào không giành focus
	h, _, err := pCreateWindowEx.Call(0x80|8|0x08000000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wstr(appName))), 0x80000000, 0, 0, 10, 10, 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("CreateWindowEx ghim: %v", err)
	}
	p.hwnd, p.scale, p.edge = h, 1, true
	if pDwmSetWindowAttr.Find() == nil {
		round := uint32(2)
		hr, _, _ := pDwmSetWindowAttr.Call(h, 33, uintptr(unsafe.Pointer(&round)), 4)
		p.edge = hr != 0
	}
	loadJSON(a.eng.path("ghim.json"), &p.st)
	a.v.Pinned = p.st.On
	return nil
}

// setPin bật hoặc tắt ghim. Đang mở bảng thì ô ghim hiện ra sau khi bảng tắt.
func (a *app) setPin(on bool) {
	a.pin.st.On = on
	saveJSON(a.eng.path("ghim.json"), a.pin.st)
	a.set(func(v *view) { v.Pinned = on })
}

func (a *app) pinView() view {
	v := a.snapshot()
	v.Hot, v.MaxH = a.pin.hot, 0
	return v
}

// pinPlace đặt ô vào chỗ đã lưu. Màn hình đổi thì kéo ô vào trong nhưng vẫn nhớ chỗ cũ,
// để cắm lại màn hình phụ thì ô về đúng nơi.
func (a *app) pinPlace() {
	p := &a.pin
	if p.hwnd == 0 {
		return
	}
	if !p.st.On || a.visible { // bảng đầy đủ đang mở thì ô ghim nhường chỗ
		if p.shown {
			p.shown, p.over, p.down, p.hot = false, false, false, ""
			pShowWindow.Call(p.hwnd, 0)
		}
		return
	}
	if p.down { // đang kéo, đừng giật ô khỏi tay
		pInvalidateRect.Call(p.hwnd, 0, 0)
		return
	}
	v := a.pinView()
	_, _, height := pinLayout(&v, barNone)
	near := a.anchor()
	if p.st.Put {
		near = box{p.st.X, p.st.Y, p.st.X + int(pinW*p.scale), p.st.Y + int(height*p.scale)}.rect()
	}
	mi, work, scale := monitorAt(near)
	if scale > 0 {
		p.scale = scale
	}
	w, h := int(math.Round(pinW*p.scale)), int(math.Round(height*p.scale))
	x, y := p.st.X, p.st.Y
	if !p.st.Put { // góc cạnh đồng hồ
		gap := int(margin * p.scale)
		x, y = work.r-gap-w, work.b-gap-h
		if int(near.t+near.b)/2 < int(mi.monitor.t+mi.monitor.b)/2 {
			y = work.t + gap
		}
	}
	x, y = fit(x, y, w, h, work)
	p.at = box{x, y, x + w, y + h}
	a.pinMove(height, work.t)
}

// pinMove đưa cửa sổ tới p.at, cộng thêm thanh nếu đang rê chuột.
func (a *app) pinMove(height float64, top int) {
	p := &a.pin
	bar := barNone
	total := int(math.Round((height + pinBar) * p.scale))
	extra := total - (p.at.b - p.at.t)
	if p.over {
		if bar = barTop; p.at.t-extra < top {
			bar = barBottom
		}
	}
	if p.down { // đang kéo thì thanh không đổi bên
		bar = p.bar
	}
	r := p.at
	if bar == barTop {
		r.t -= extra
	} else if bar == barBottom {
		r.b += extra
	}
	p.bar, p.shown = bar, true
	// 0x100: đừng chép hình cũ sang, vì ô dài thêm về phía trên thì hình cũ nằm lệch
	pSetWindowPos.Call(p.hwnd, ^uintptr(0), i32(r.l), i32(r.t), i32(r.r-r.l), i32(r.b-r.t), 0x10|0x40|0x100)
	pInvalidateRect.Call(p.hwnd, 0, 0)
	pUpdateWindow.Call(p.hwnd)
}

func (a *app) pinPaint() {
	p := &a.pin
	var ps paintInfo
	dc, _, _ := pBeginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	v := a.pinView()
	d, hits := drawPin(&v, p.bar, p.edge, p.scale)
	p.hits = hits
	pBitBlt.Call(dc, 0, 0, uintptr(d.w), uintptr(d.h), d.dc, 0, 0, 0xCC0020)
	d.free()
	pEndPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (a *app) pinHover(over bool, id string) {
	p := &a.pin
	if !p.shown || p.down || (p.over == over && p.hot == id) {
		return
	}
	grow := p.over != over
	p.over, p.hot = over, id
	if grow {
		a.pinPlace()
	} else {
		pInvalidateRect.Call(p.hwnd, 0, 0)
	}
}

func (a *app) pinDrag() {
	p := &a.pin
	var c point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&c)))
	dx, dy := int(c.x-p.from.x), int(c.y-p.from.y)
	if slack := 4 * p.scale; !p.moved && math.Abs(float64(dx)) < slack && math.Abs(float64(dy)) < slack {
		return
	}
	p.moved = true
	w, h := p.at.r-p.at.l, p.at.b-p.at.t
	p.at = box{p.x0 + dx, p.y0 + dy, p.x0 + dx + w, p.y0 + dy + h}
	v := a.pinView()
	_, _, height := pinLayout(&v, barNone)
	if _, _, scale := monitorAt(p.at.rect()); scale > 0 && scale != p.scale { // qua màn hình có độ phóng khác
		p.scale = scale
		p.at.r, p.at.b = p.at.l+int(math.Round(pinW*scale)), p.at.t+int(math.Round(height*scale))
	}
	a.pinMove(height, p.at.t)
}

// pinDrop: thả chuột. Kéo thì lưu chỗ mới, không kéo thì là một cú bấm.
func (a *app) pinDrop(lp uintptr) {
	p := &a.pin
	if !p.down {
		return
	}
	p.down = false // đặt trước, vì ReleaseCapture gọi ngược lại WM_CAPTURECHANGED
	pReleaseCapture.Call()
	if p.moved {
		a.pinSave()
		return
	}
	id := hitAt(p.hits, p.scale, lp)
	if p.press != id {
		return
	}
	spot := p.at
	switch id {
	case "close":
		a.setPin(false)
	case "unpin": // bỏ ghim thì bung thành bảng thường, bấm ra ngoài là tắt
		a.setPin(false)
		a.showAt(&spot)
	default:
		a.showAt(&spot)
	}
}

func (a *app) pinSave() {
	p := &a.pin
	_, work, _ := monitorAt(p.at.rect())
	p.st.X, p.st.Y = fit(p.at.l, p.at.t, p.at.r-p.at.l, p.at.b-p.at.t, work)
	p.st.Put = true
	saveJSON(a.eng.path("ghim.json"), p.st)
	a.pinPlace()
	a.pinCheck()
}

// pinCheck: chuột đã ra khỏi ô mà Windows không báo thì tự cất thanh đi.
func (a *app) pinCheck() {
	p := &a.pin
	var c point
	var r rect
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&c)))
	pGetWindowRect.Call(p.hwnd, uintptr(unsafe.Pointer(&r)))
	if c.x < r.l || c.x >= r.r || c.y < r.t || c.y >= r.b {
		a.pinHover(false, "")
	}
}

func (a *app) pinProc(hwnd, msg, wp, lp uintptr) uintptr {
	defer crashed()
	p := &a.pin
	switch uint32(msg) {
	case 0x0F: // WM_PAINT
		a.pinPaint()
		return 0
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0x21: // WM_MOUSEACTIVATE: bấm vào không giành focus
		return 3
	case 0x201: // WM_LBUTTONDOWN
		p.down, p.moved, p.press = true, false, hitAt(p.hits, p.scale, lp)
		p.x0, p.y0 = p.at.l, p.at.t
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p.from)))
		pSetCapture.Call(hwnd)
		return 0
	case 0x200: // WM_MOUSEMOVE
		if p.down {
			if p.press == "" {
				a.pinDrag()
			}
			return 0
		}
		t := mouseTrack{size: 24, flags: 2, hwnd: hwnd}
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&t)))
		a.pinHover(true, hitAt(p.hits, p.scale, lp))
		return 0
	case 0x2A3: // WM_MOUSELEAVE
		a.pinHover(false, "")
		return 0
	case 0x202: // WM_LBUTTONUP
		a.pinDrop(lp)
		return 0
	case 0x215: // WM_CAPTURECHANGED: bị cửa sổ khác giành chuột giữa lúc kéo
		if p.down {
			p.down = false
			if p.moved {
				a.pinSave()
			}
		}
		return 0
	case 0x205: // chuột phải
		a.menu()
		return 0
	case 0x2E0: // WM_DPICHANGED: lúc kéo thì pinDrag tự lo
		a.pinPlace()
		return 0
	case 0x10: // WM_CLOSE: không ai được đóng riêng ô này
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}
