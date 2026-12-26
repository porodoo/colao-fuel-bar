// Kim Xăng Cờ Lao cho Windows: icon cạnh đồng hồ, bảng khi bấm vào, thông báo.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	appName   = "Kim Xăng Cờ Lao"
	className = "KimXangCoLaoPanel"
	setupPage = "https://code.claude.com/docs/en/setup#install-claude-code"
	wmTray    = 0x8001 // bấm vào icon
	wmUpdated = 0x8002 // có số mới
	wmAlert   = 0x8003 // có thông báo cần hiện
	wmShow    = 0x8004 // mở app lần nữa khi đang chạy
	margin    = 12.0
)

type app struct {
	eng     *engine
	hwnd    uintptr
	icon    uintptr
	logo    uintptr
	taskbar uint32 // Windows báo khi thanh taskbar khởi động lại

	mu     sync.Mutex
	v      view
	alerts []string
	since  time.Time // lúc bắt đầu chờ người dùng cài hoặc đăng nhập
	was    string    // trạng thái lúc đó, để biết khi nào xong

	force int32
	kick  chan struct{}

	// từ đây trở xuống chỉ luồng giao diện dùng
	visible bool
	hidden  time.Time
	hits    []hit
	scale   float64
	maxH    float64
	from    *box // bảng đang bung ra từ ô ghim ở chỗ này, nil là mở từ icon
	pin     pinWindow
}

func newApp(eng *engine) *app {
	a := &app{eng: eng, kick: make(chan struct{}, 1), scale: 1}
	a.v = view{Lang: readText(eng.path("lang")), Span: "today", Dark: darkMode()}
	if a.v.Lang != "vi" && a.v.Lang != "en" {
		a.v.Lang = "en"
		if lang, _, _ := kernel32.NewProc("GetUserDefaultUILanguage").Call(); lang&0x3FF == 0x2A { // tiếng Việt
			a.v.Lang = "vi"
		}
	}
	a.publish(nil, false)
	eng.notify = func(name string, pct int, reset float64) {
		a.mu.Lock()
		a.alerts = append(a.alerts, a.v.alertText(name, pct, reset))
		a.mu.Unlock()
		a.post(wmAlert)
	}
	return a
}

func (a *app) post(msg uintptr) {
	if a.hwnd != 0 {
		pPostMessage.Call(a.hwnd, msg, 0, 0)
	}
}

// ---------- lấy số, chạy ở luồng riêng ----------

func (a *app) publish(t *tokens, asked bool) {
	five, week, note, waiting := a.eng.current()
	a.mu.Lock()
	a.v.Five, a.v.Week, a.v.Note, a.v.Waiting = five, week, note, waiting
	if t != nil {
		a.v.Tok = *t
	}
	if asked {
		a.v.Loaded = true
		a.v.Asking = atomic.LoadInt32(&a.force) == 1
		// cài hoặc đăng nhập xong thì trạng thái đổi. Bỏ ngang thì thôi chờ sau 10 phút.
		if a.v.Busy != "" && ((note != a.was && note != "failed") || time.Since(a.since) > 10*time.Minute) {
			a.v.Busy = ""
		}
	}
	a.mu.Unlock()
	a.post(wmUpdated)
}

func (a *app) busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.v.Busy != ""
}

func (a *app) worker() {
	defer crashed()
	var read time.Time // lần đọc log token gần nhất
	for kicked := true; ; {
		force := atomic.SwapInt32(&a.force, 0) == 1
		if force {
			time.Sleep(a.eng.cooldown())
		}
		a.eng.poll(force || a.busy())
		a.publish(nil, true)
		every := time.Duration(a.eng.config().TokensSeconds) * time.Second
		if kicked || time.Since(read) >= every {
			t := a.eng.tokens()
			a.publish(&t, true)
			read = time.Now()
		}
		wait := every - time.Since(read)
		if wait > 30*time.Second {
			wait = 30 * time.Second
		}
		if a.busy() {
			wait = 6 * time.Second
		}
		select {
		case <-a.kick: // mở bảng hoặc bấm Làm mới
			kicked = true
		case <-time.After(wait):
			kicked = false
		}
	}
}

func (a *app) refresh(force bool) {
	if force {
		atomic.StoreInt32(&a.force, 1)
	}
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *app) snapshot() view {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.v
	v.Now, v.MaxH = a.eng.now(), a.maxH
	return v
}

func (a *app) set(f func(v *view)) {
	a.mu.Lock()
	f(&a.v)
	a.mu.Unlock()
	a.update()
}

// ---------- icon cạnh đồng hồ ----------

// tray cập nhật icon, chưa có thì thêm. Có text thì hiện thêm thông báo.
func (a *app) tray(text string) bool {
	v := a.snapshot()
	n := notifyIcon{size: 976, hwnd: a.hwnd, id: 1, flags: 1 | 2 | 4, callback: wmTray}
	size, _, _ := pGetSystemMetrics.Call(49) // cỡ icon nhỏ
	s, lvl := v.badge()
	n.icon = makeIcon(badge(s, lvl, int(size)))
	copyW(n.tip[:], v.tip())
	if text != "" {
		n.flags |= 0x10
		copyW(n.title[:], appName)
		copyW(n.info[:], text)
		n.infoFlags, n.balloonIcon = 4|0x20, a.logo
	}
	ok, _, _ := pNotifyIcon.Call(1, uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		ok, _, _ = pNotifyIcon.Call(0, uintptr(unsafe.Pointer(&n)))
	}
	if ok == 0 && text != "" { // Windows chê icon thì vẫn phải báo, dùng icon có sẵn
		n.infoFlags, n.balloonIcon = 1, 0
		ok, _, _ = pNotifyIcon.Call(1, uintptr(unsafe.Pointer(&n)))
	}
	if a.icon != 0 {
		pDestroyIcon.Call(a.icon)
	}
	a.icon = n.icon
	return ok != 0
}

func (a *app) flushAlerts() {
	a.mu.Lock()
	list := a.alerts
	a.alerts = nil
	a.mu.Unlock()
	if len(list) > 0 {
		a.tray(strings.Join(list, "\n"))
	}
}

func (a *app) menu() {
	v := a.snapshot()
	m, _, _ := pCreatePopupMenu.Call()
	add := func(id, flags uintptr, s string) {
		pAppendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(wstr(s))))
	}
	add(1, 0, v.t("Mở", "Open"))
	add(2, 0, v.t("Làm mới", "Refresh"))
	auto := startsWithWindows()
	add(5, map[bool]uintptr{true: 8}[v.Pinned], v.t("Ghim lên màn hình", "Pin to screen"))
	add(3, map[bool]uintptr{true: 8}[auto], v.t("Mở cùng Windows", "Start with Windows"))
	add(0, 0x800, "")
	add(4, 0, v.t("Thoát", "Quit"))
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pSetForeground.Call(a.hwnd) // không có dòng này thì bấm ra ngoài menu không tắt
	id, _, _ := pTrackPopupMenu.Call(m, 0x100|0x80|2, i32(int(p.x)), i32(int(p.y)), 0, a.hwnd, 0)
	pDestroyMenu.Call(m)
	switch id {
	case 1:
		a.show()
	case 2:
		a.click("refresh")
	case 3:
		setStartWithWindows(!auto)
	case 4:
		a.click("quit")
	case 5:
		a.click("pin")
	}
}

// ---------- bảng ----------

func (a *app) anchor() rect {
	id := iconID{size: 40, hwnd: a.hwnd, id: 1}
	var r rect
	if hr, _, _ := pNotifyIconRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&r))); hr == 0 && r.r > r.l {
		return r
	}
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return rect{p.x, p.y, p.x + 1, p.y + 1}
}

// place đặt bảng sát icon hoặc sát ô ghim, luôn nằm trọn trong màn hình.
func (a *app) place(show bool) {
	icon := a.anchor()
	if a.from != nil {
		icon = a.from.rect()
	}
	mi, work, scale := monitorAt(icon)
	if scale > 0 {
		a.scale = scale
	}
	gap := int(margin * a.scale)
	a.maxH = float64(work.b-work.t-2*gap) / a.scale
	v := a.snapshot()
	d, hits := draw(&v, a.scale)
	w, h := d.w, d.h
	d.free()
	a.hits = hits
	x := clamp(int(icon.l+icon.r)/2-w/2, work.l+gap, work.r-w-gap)
	y := work.b - h - gap
	if int(icon.t+icon.b)/2 < int(mi.monitor.t+mi.monitor.b)/2 { // taskbar nằm phía trên
		y = work.t + gap
	}
	if a.from != nil {
		x, y = beside(*a.from, w, h, work)
	}
	flags := uintptr(0x10)
	if show {
		flags = 0x40
	}
	pSetWindowPos.Call(a.hwnd, ^uintptr(0), i32(x), i32(y), i32(w), i32(h), flags)
	pInvalidateRect.Call(a.hwnd, 0, 0)
}

func (a *app) show() { a.showAt(nil) }

func (a *app) showAt(from *box) {
	a.visible, a.from = true, from
	a.place(true)
	a.pinPlace()
	pSetForeground.Call(a.hwnd)
	a.refresh(false)
}

func (a *app) hide() {
	if a.visible {
		a.visible, a.hidden = false, time.Now()
		pShowWindow.Call(a.hwnd, 0)
		a.pinPlace()
	}
}

func (a *app) update() {
	a.tray("")
	if a.visible {
		a.place(false)
	}
	a.pinPlace()
}

func (a *app) paint() {
	var ps paintInfo
	dc, _, _ := pBeginPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	v := a.snapshot()
	d, hits := draw(&v, a.scale)
	a.hits = hits
	pBitBlt.Call(dc, 0, 0, uintptr(d.w), uintptr(d.h), d.dc, 0, 0, 0xCC0020)
	d.free()
	pEndPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (a *app) hover(id string) {
	a.mu.Lock()
	changed := a.v.Hot != id
	a.v.Hot = id
	a.mu.Unlock()
	if changed {
		pInvalidateRect.Call(a.hwnd, 0, 0)
	}
}

func (a *app) click(id string) {
	switch id {
	case "vi", "en":
		os.WriteFile(a.eng.path("lang"), []byte(id), 0o600)
		a.set(func(v *view) { v.Lang = id })
	case "today", "week", "month":
		a.set(func(v *view) { v.Span = id })
	case "refresh":
		a.refresh(true)
		a.set(func(v *view) { v.Asking = true })
	case "pin":
		on := !a.pin.st.On
		a.setPin(on)
		if on {
			a.hide() // bảng thu lại thành ô ghim
		}
	case "quit":
		pDestroyWindow.Call(a.hwnd)
	case "install":
		open(setupPage, "")
		a.wait("install")
	case "login": // Claude Code tự lo phần đăng nhập trên trình duyệt, app không thấy mật khẩu
		if l := a.eng.find(); len(l) > 0 {
			open(l[0], "auth login")
			a.wait("login")
		}
	}
}

func (a *app) wait(what string) {
	a.set(func(v *view) {
		if v.Busy == "" {
			a.was = v.Note
		}
		v.Busy, a.since = what, time.Now()
	})
	a.refresh(true)
}

func (a *app) proc(hwnd, msg, wp, lp uintptr) uintptr {
	defer crashed()
	switch uint32(msg) {
	case wmTray:
		switch uint32(lp) {
		case 0x202: // chuột trái. Bảng vừa tự tắt vì chính cú bấm này thì đừng mở lại.
			if a.visible {
				a.hide()
			} else if time.Since(a.hidden) > 400*time.Millisecond {
				a.show()
			}
		case 0x205: // chuột phải
			a.menu()
		case 0x405: // bấm vào thông báo
			a.show()
		}
		return 0
	case wmUpdated:
		a.update()
		return 0
	case wmAlert:
		a.flushAlerts()
		return 0
	case wmShow:
		a.show()
		return 0
	case a.taskbar:
		a.tray("")
		return 0
	case 0x0F: // WM_PAINT
		a.paint()
		return 0
	case 0x14: // WM_ERASEBKGND: đã vẽ kín, khỏi xoá nền cho đỡ nháy
		return 1
	case 0x06: // WM_ACTIVATE: bấm ra ngoài thì tắt bảng
		if wp&0xFFFF == 0 {
			a.hide()
		}
		return 0
	case 0x112: // WM_SYSCOMMAND: Alt+F4 chỉ tắt bảng, không thoát app
		if wp&0xFFF0 == 0xF060 {
			a.hide()
			return 0
		}
	case 0x10: // WM_CLOSE: -quit gửi
		pDestroyWindow.Call(hwnd)
		return 0
	case 0x100: // phím Esc
		if wp == 0x1B {
			a.hide()
		}
		return 0
	case 0x113: // WM_TIMER: đếm ngược chạy theo giờ thật
		if a.visible {
			pInvalidateRect.Call(hwnd, 0, 0)
		} else if a.pin.shown {
			a.pinCheck()
			pInvalidateRect.Call(a.pin.hwnd, 0, 0)
		}
		return 0
	case 0x7E: // WM_DISPLAYCHANGE: cắm, rút màn hình hoặc đổi độ phân giải
		a.pinPlace()
		return 0
	case 0x200: // WM_MOUSEMOVE
		t := mouseTrack{size: 24, flags: 2, hwnd: hwnd}
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&t)))
		a.hover(hitAt(a.hits, a.scale, lp))
		return 0
	case 0x2A3: // WM_MOUSELEAVE
		a.hover("")
		return 0
	case 0x202: // WM_LBUTTONUP
		a.click(hitAt(a.hits, a.scale, lp))
		return 0
	case 0x1A: // WM_SETTINGCHANGE: đổi sáng / tối, dời taskbar
		if d := darkMode(); d != a.snapshot().Dark {
			a.set(func(v *view) { v.Dark = d })
		}
		a.pinPlace()
	case 0x02: // WM_DESTROY
		n := notifyIcon{size: 976, hwnd: hwnd, id: 1}
		pNotifyIcon.Call(2, uintptr(unsafe.Pointer(&n)))
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func (a *app) window() error {
	inst, _, _ := pGetModuleHandle.Call(0)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	name := wstr(className)
	wc := wndClass{size: 80, style: 0x20000, proc: syscall.NewCallback(a.proc), instance: inst, cursor: cursor, name: name}
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %v", err)
	}
	msg, _, _ := pRegisterMessage.Call(uintptr(unsafe.Pointer(wstr("TaskbarCreated"))))
	a.taskbar = uint32(msg)
	h, _, err := pCreateWindowEx.Call(0x80|8, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wstr(appName))), 0x80000000, 0, 0, 10, 10, 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("CreateWindowEx: %v", err)
	}
	a.hwnd = h
	if pDwmSetWindowAttr.Find() == nil { // bo góc trên Windows 11, Windows 10 bỏ qua
		round := uint32(2)
		pDwmSetWindowAttr.Call(h, 33, uintptr(unsafe.Pointer(&round)), 4)
	}
	big, _, _ := pGetSystemMetrics.Call(11)
	a.logo = makeIcon(gauge(int(big)))
	pSetTimer.Call(h, 1, 5000, 0)
	return a.pinWindow(inst, cursor)
}

func dispatch(m *message) bool {
	if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(m)), 0, 0, 0); int32(r) <= 0 {
		return false
	}
	pTranslateMessage.Call(uintptr(unsafe.Pointer(m)))
	pDispatchMessage.Call(uintptr(unsafe.Pointer(m)))
	return true
}

func dataDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "KimXangCoLao") }

// crashed ghi lỗi ra file, vì app không có cửa sổ dòng lệnh để in.
func crashed() {
	if r := recover(); r != nil {
		os.MkdirAll(dataDir(), 0o755)
		os.WriteFile(filepath.Join(dataDir(), "loi.txt"), []byte(fmt.Sprintf("%s\n%v\n\n%s", time.Now().Format(time.RFC3339), r, debug.Stack())), 0o600)
		os.Exit(1)
	}
}

func running() uintptr {
	h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(wstr(className))), 0)
	return h
}

func main() {
	runtime.LockOSThread() // Windows bắt giao diện phải ở đúng một luồng
	defer crashed()
	if pSetDpiContext.Find() == nil {
		pSetDpiContext.Call(^uintptr(3)) // nét trên màn hình phóng to
	}
	sysDLL("ole32.dll").NewProc("CoInitializeEx").Call(0, 2|4) // ShellExecute cần khi mở trình duyệt
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch {
	case mode == "-shots" && len(os.Args) == 3: // vẽ thử mọi màn hình, xem shots_windows.go
		os.Exit(shots(os.Args[2]))
	case mode == "-has-claude": // install.ps1 hỏi: máy đã có Claude Code chưa
		home, _ := os.UserHomeDir()
		if len(newEngine(home, dataDir()).find()) == 0 {
			os.Exit(1)
		}
		return
	case mode == "-quit": // install.ps1 và uninstall.ps1 dùng để tắt app cho êm
		pPostMessage.Call(running(), 0x10, 0, 0)
		for i := 0; i < 50 && running() != 0; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		return
	}
	if _, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(wstr("KimXangCoLao")))); err == syscall.Errno(183) {
		pAllowForeground.Call(0xFFFFFFFF)
		if h := running(); h != 0 && mode != "-tray" { // đang chạy rồi thì mở bảng của app đang chạy
			pPostMessage.Call(h, wmShow, 0, 0)
		}
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}
	a := newApp(newEngine(home, dataDir()))
	if err := a.window(); err != nil {
		panic(err)
	}
	for i := 0; i < 20 && !a.tray(""); i++ { // vừa bật máy thì taskbar có thể chưa sẵn sàng
		time.Sleep(500 * time.Millisecond)
	}
	go a.worker()
	if mode != "-tray" {
		a.show()
	} else {
		a.pinPlace()
	}
	for m := new(message); dispatch(m); {
	}
}
