// Phần gọi thẳng Windows: vẽ chữ, ảnh, icon, registry.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const exeExt = ".exe"

func hideConsole(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

func sysDLL(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", name))
}

var (
	user32, gdi32, shell32 = sysDLL("user32.dll"), sysDLL("gdi32.dll"), sysDLL("shell32.dll")
	kernel32, advapi32     = sysDLL("kernel32.dll"), sysDLL("advapi32.dll")
	dwmapi                 = sysDLL("dwmapi.dll")

	pRegisterClassEx    = user32.NewProc("RegisterClassExW")
	pCreateWindowEx     = user32.NewProc("CreateWindowExW")
	pDefWindowProc      = user32.NewProc("DefWindowProcW")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pSetForeground      = user32.NewProc("SetForegroundWindow")
	pGetMessage         = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessage    = user32.NewProc("DispatchMessageW")
	pPostMessage        = user32.NewProc("PostMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pRegisterMessage    = user32.NewProc("RegisterWindowMessageW")
	pFindWindow         = user32.NewProc("FindWindowW")
	pSetTimer           = user32.NewProc("SetTimer")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pGetWindowRect      = user32.NewProc("GetWindowRect")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pSetCursorPos       = user32.NewProc("SetCursorPos")
	pSetCapture         = user32.NewProc("SetCapture")
	pReleaseCapture     = user32.NewProc("ReleaseCapture")
	pUpdateWindow       = user32.NewProc("UpdateWindow")
	pIsWindowVisible    = user32.NewProc("IsWindowVisible")
	pSendMessage        = user32.NewProc("SendMessageW")
	pLoadCursor         = user32.NewProc("LoadCursorW")
	pTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	pMonitorFromRect    = user32.NewProc("MonitorFromRect")
	pGetMonitorInfo     = user32.NewProc("GetMonitorInfoW")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pAllowForeground    = user32.NewProc("AllowSetForegroundWindow")
	pGetDpiForMonitor   = sysDLL("shcore.dll").NewProc("GetDpiForMonitor")
	pSetDpiContext      = user32.NewProc("SetProcessDpiAwarenessContext")
	pCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	pAppendMenu         = user32.NewProc("AppendMenuW")
	pTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	pDestroyMenu        = user32.NewProc("DestroyMenu")
	pCreateIconIndirect = user32.NewProc("CreateIconIndirect")
	pDestroyIcon        = user32.NewProc("DestroyIcon")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pDrawText           = user32.NewProc("DrawTextW")
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap       = gdi32.NewProc("CreateBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pCreateFont         = gdi32.NewProc("CreateFontW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pGdiFlush           = gdi32.NewProc("GdiFlush")
	pNotifyIcon         = shell32.NewProc("Shell_NotifyIconW")
	pNotifyIconRect     = shell32.NewProc("Shell_NotifyIconGetRect")
	pShellExecute       = shell32.NewProc("ShellExecuteW")
	pCreateMutex        = kernel32.NewProc("CreateMutexW")
	pGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	pRegGetValue        = advapi32.NewProc("RegGetValueW")
	pRegSetKeyValue     = advapi32.NewProc("RegSetKeyValueW")
	pRegDeleteKeyValue  = advapi32.NewProc("RegDeleteKeyValueW")
	pDwmSetWindowAttr   = dwmapi.NewProc("DwmSetWindowAttribute")
)

type (
	point struct{ x, y int32 }
	rect  struct{ l, t, r, b int32 }
	guid  struct {
		a    uint32
		b, c uint16
		d    [8]byte
	}
	wndClass struct {
		size, style                              uint32
		proc                                     uintptr
		clsExtra, wndExtra                       int32
		instance, icon, cursor, background, menu uintptr
		name                                     *uint16
		iconSm                                   uintptr
	}
	message struct {
		hwnd           uintptr
		msg            uint32
		wparam, lparam uintptr
		time           uint32
		pt             point
		private        uint32
	}
	paintInfo struct {
		hdc      uintptr
		erase    int32
		rc       rect
		restore  int32
		update   int32
		reserved [32]byte
	}
	notifyIcon struct {
		size        uint32
		hwnd        uintptr
		id, flags   uint32
		callback    uint32
		icon        uintptr
		tip         [128]uint16
		state, mask uint32
		info        [256]uint16
		version     uint32
		title       [64]uint16
		infoFlags   uint32
		guid        guid
		balloonIcon uintptr
	}
	iconID struct {
		size uint32
		hwnd uintptr
		id   uint32
		guid guid
	}
	monitorInfo struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}
	mouseTrack struct {
		size, flags uint32
		hwnd        uintptr
		hover       uint32
	}
	bitmapInfo struct {
		size                   uint32
		w, h                   int32
		planes, bits           uint16
		compression, imageSize uint32
		xppm, yppm             int32
		used, important        uint32
	}
	iconInfo struct {
		icon        int32
		xhot, yhot  uint32
		mask, color uintptr
	}
)

// Kích thước phải khớp với Windows 64-bit, sai là không biên dịch được.
var (
	_ [unsafe.Sizeof(notifyIcon{}) - 976]byte
	_ [976 - unsafe.Sizeof(notifyIcon{})]byte
	_ [unsafe.Sizeof(wndClass{}) - 80]byte
	_ [80 - unsafe.Sizeof(wndClass{})]byte
	_ [unsafe.Sizeof(message{}) - 48]byte
	_ [48 - unsafe.Sizeof(message{})]byte
	_ [unsafe.Sizeof(paintInfo{}) - 72]byte
	_ [72 - unsafe.Sizeof(paintInfo{})]byte
	_ [unsafe.Sizeof(iconID{}) - 40]byte
	_ [40 - unsafe.Sizeof(iconID{})]byte
	_ [unsafe.Sizeof(monitorInfo{}) - 40]byte
	_ [40 - unsafe.Sizeof(monitorInfo{})]byte
	_ [unsafe.Sizeof(bitmapInfo{}) - 40]byte
	_ [40 - unsafe.Sizeof(bitmapInfo{})]byte
	_ [unsafe.Sizeof(iconInfo{}) - 32]byte
	_ [32 - unsafe.Sizeof(iconInfo{})]byte
	_ [unsafe.Sizeof(mouseTrack{}) - 24]byte
	_ [24 - unsafe.Sizeof(mouseTrack{})]byte
)

func wstr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func copyW(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1:len(dst)-1], 0)
	}
	copy(dst, u)
}

func i32(v int) uintptr { return uintptr(uint32(int32(v))) }

// ---------- ảnh trong bộ nhớ, vừa vẽ tay vừa để Windows viết chữ ----------

type dib struct {
	canvas
	dc, bmp, old uintptr
}

func newDIB(w, h int) *dib {
	d := &dib{}
	d.w, d.h = w, h
	d.dc, _, _ = pCreateCompatibleDC.Call(0)
	bi := bitmapInfo{size: 40, w: int32(w), h: int32(-h), planes: 1, bits: 32}
	var bits unsafe.Pointer
	d.bmp, _, _ = pCreateDIBSection.Call(d.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if d.bmp == 0 || bits == nil {
		panic("CreateDIBSection")
	}
	d.old, _, _ = pSelectObject.Call(d.dc, d.bmp)
	d.px = unsafe.Slice((*uint32)(bits), w*h)
	return d
}

func (d *dib) free() {
	pSelectObject.Call(d.dc, d.old)
	pDeleteObject.Call(d.bmp)
	pDeleteDC.Call(d.dc)
	d.px = nil
}

func (d *dib) save(path string) error {
	m := image.NewNRGBA(image.Rect(0, 0, d.w, d.h))
	for i, p := range d.px {
		m.SetNRGBA(i%d.w, i/d.w, color.NRGBA{uint8(p >> 16), uint8(p >> 8), uint8(p), 255})
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, m)
}

type fontKey struct{ px, weight, quality int }

var fonts = map[fontKey]uintptr{} // chỉ dùng ở luồng giao diện

func font(k fontKey) uintptr {
	if f := fonts[k]; f != 0 {
		return f
	}
	f, _, _ := pCreateFont.Call(i32(-k.px), 0, 0, 0, uintptr(k.weight), 0, 0, 0, 1, 0, 0, uintptr(k.quality), 0, uintptr(unsafe.Pointer(wstr("Segoe UI"))))
	fonts[k] = f
	return f
}

const (
	dtCenter, dtRight, dtVCenter, dtWrap, dtSingle = 0x1, 0x2, 0x4, 0x10, 0x20
	dtNoClip, dtCalc, dtNoPrefix, dtEllipsis       = 0x100, 0x400, 0x800, 0x8000
	clearType, grayscale                           = 5, 4
)

func drawText(dc uintptr, s string, r *rect, f uintptr, col uint32, flags uintptr) {
	old, _, _ := pSelectObject.Call(dc, f)
	pSetBkMode.Call(dc, 1)
	pSetTextColor.Call(dc, uintptr(col>>16&255|col&0xFF00|col&255<<16)) // Windows xếp ngược: 0xBBGGRR
	u, _ := syscall.UTF16FromString(s)
	pDrawText.Call(dc, uintptr(unsafe.Pointer(&u[0])), i32(len(u)-1), uintptr(unsafe.Pointer(r)), flags|dtNoPrefix)
	pSelectObject.Call(dc, old)
}

func fontPx(size, scale float64) int { return int(math.Round(size * scale)) }

// draw vẽ cả bảng ra ảnh.
func draw(v *view, scale float64) (*dib, []hit) {
	probe := newDIB(1, 1)
	ops, hits, height := layout(v, func(s string, size float64, weight int, w float64) float64 {
		r := rect{0, 0, int32(w * scale), 0}
		drawText(probe.dc, s, &r, font(fontKey{fontPx(size, scale), weight, clearType}), 0, dtWrap|dtCalc)
		return math.Ceil(float64(r.b) / scale)
	})
	probe.free()
	return render(v, ops, panelW, height, scale), hits
}

// drawPin vẽ ô ghim. edge: tự kẻ viền, vì Windows 10 không viền giùm.
func drawPin(v *view, bar int, edge bool, scale float64) (*dib, []hit) {
	ops, hits, height := pinLayout(v, bar)
	d := render(v, ops, pinW, height, scale)
	if edge {
		w, h, col := float64(d.w), float64(d.h), v.pal().hot
		for _, r := range [][4]float64{{0, 0, w, 1}, {0, h - 1, w, 1}, {0, 0, 1, h}, {w - 1, 0, 1, h}} {
			d.roundRect(r[0], r[1], r[2], r[3], 0, col)
		}
	}
	return d, hits
}

func render(v *view, ops []op, width, height, scale float64) *dib {
	d := newDIB(int(math.Round(width*scale)), int(math.Round(height*scale)))
	bg := v.pal().bg | 0xFF000000
	for i := range d.px {
		d.px[i] = bg
	}
	for _, o := range ops {
		if o.icon != "" {
			d.icon(o.icon, o.x*scale, o.y*scale, o.w*scale, o.col)
		} else if !o.text {
			d.roundRect(o.x*scale, o.y*scale, o.w*scale, math.Max(1, o.h*scale), o.r*scale, o.col)
		}
	}
	for _, o := range ops {
		if o.text {
			r := rect{int32(math.Round(o.x * scale)), int32(math.Round(o.y * scale)), int32(math.Round((o.x + o.w) * scale)), int32(math.Round((o.y + o.h) * scale))}
			flags := uintptr(dtSingle | dtVCenter | dtEllipsis | dtNoClip) // không cắt chân chữ g, y và dấu tiếng Việt
			if o.wrap {
				flags = dtWrap
				r.b += int32(4 * scale)
			}
			flags |= [...]uintptr{0, dtCenter, dtRight}[o.align]
			drawText(d.dc, o.s, &r, font(fontKey{fontPx(o.size, scale), o.weight, clearType}), o.col, flags)
		}
	}
	pGdiFlush.Call()
	return d
}

// badge vẽ ô vuông có số để đặt cạnh đồng hồ.
func badge(s string, lvl, size int) *canvas {
	c := newCanvas(size, size)
	n := float64(size)
	c.roundRect(0, 0, n, n, n*0.22, map[int]uint32{-1: 0x6B6E75, 0: 0x2F6FED, 1: 0xD97706, 2: 0xDC3238}[lvl])
	if s == "100" {
		c.hundred()
		return c
	}
	d := newDIB(size, size) // chữ trắng trên nền đen, độ sáng chính là độ phủ
	defer d.free()
	for i := range d.px {
		d.px[i] = 0
	}
	r := rect{int32(-size), int32(-size), int32(2 * size), int32(2*size) - int32(size/16)}
	drawText(d.dc, s, &r, font(fontKey{int(math.Round(n * 0.72)), 600, grayscale}), 0xFFFFFF, dtSingle|dtVCenter|dtCenter)
	pGdiFlush.Call()
	for i, p := range d.px {
		c.blend(i%size, i/size, 0xFFFFFF, float64(p>>8&255)/255)
	}
	return c
}

func makeIcon(c *canvas) uintptr {
	d := newDIB(c.w, c.h)
	defer d.free()
	copy(d.px, c.px)
	pGdiFlush.Call()
	zero := make([]byte, (c.w+15)/16*2*c.h)
	mask, _, _ := pCreateBitmap.Call(uintptr(c.w), uintptr(c.h), 1, 1, uintptr(unsafe.Pointer(&zero[0])))
	pSelectObject.Call(d.dc, d.old) // ảnh đang được chọn thì không tạo icon được
	info := iconInfo{icon: 1, mask: mask, color: d.bmp}
	h, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	pDeleteObject.Call(mask)
	return h
}

// ---------- registry ----------

const (
	runCmdline = `"%s" -tray`
	hkcu       = 0x80000001
	runKey     = `Software\Microsoft\Windows\CurrentVersion\Run`
	themeKey   = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	runName    = "KimXangCoLao"
)

func darkMode() bool {
	v, n := uint32(1), uint32(4)
	r, _, _ := pRegGetValue.Call(hkcu, uintptr(unsafe.Pointer(wstr(themeKey))), uintptr(unsafe.Pointer(wstr("AppsUseLightTheme"))), 0x10, 0,
		uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&n)))
	return r == 0 && v == 0
}

func startsWithWindows() bool {
	r, _, _ := pRegGetValue.Call(hkcu, uintptr(unsafe.Pointer(wstr(runKey))), uintptr(unsafe.Pointer(wstr(runName))), 2, 0, 0, 0)
	return r == 0
}

func setStartWithWindows(on bool) {
	if !on {
		pRegDeleteKeyValue.Call(hkcu, uintptr(unsafe.Pointer(wstr(runKey))), uintptr(unsafe.Pointer(wstr(runName))))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	u, err := syscall.UTF16FromString(fmt.Sprintf(runCmdline, exe))
	if err != nil {
		return
	}
	pRegSetKeyValue.Call(hkcu, uintptr(unsafe.Pointer(wstr(runKey))), uintptr(unsafe.Pointer(wstr(runName))), 1, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
}

func open(file, args string) {
	pShellExecute.Call(0, uintptr(unsafe.Pointer(wstr("open"))), uintptr(unsafe.Pointer(wstr(file))), uintptr(unsafe.Pointer(wstr(args))), 0, 1)
}
