package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type fakeClaude struct {
	*engine
	t      float64
	calls  int
	busy   bool
	server map[string]reading
	saved  map[string]reading
	savedT float64
	alerts []string
}

func p(v float64) *float64 { return &v }

func at(s string) float64 {
	loc, _ := time.LoadLocation("Asia/Saigon")
	t, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		panic(err)
	}
	return float64(t.Unix())
}

func newFake(t *testing.T) *fakeClaude {
	dir := t.TempDir()
	f := &fakeClaude{t: at("2026-12-25 14:30")}
	f.engine = newEngine(dir, filepath.Join(dir, "data"))
	f.now = func() float64 { return f.t }
	f.notify = func(n string, pct int, _ float64) { f.alerts = append(f.alerts, fmt.Sprint(n, pct)) }
	f.find = func() []string { return []string{"claude"} }
	f.server = map[string]reading{"five_hour": {6, p(at("2026-12-25 19:20"))}, "seven_day": {99, p(at("2026-12-30 08:00"))}}
	f.store(f.t - 10)
	f.run = func(_ string, _ time.Duration, args ...string) (string, string, error) {
		f.calls++
		if !f.busy && f.t-f.savedT >= 60 {
			f.store(f.t)
		}
		s := ""
		loc, _ := time.LoadLocation("Asia/Saigon")
		for _, n := range []string{"five_hour", "seven_day"} {
			r, ok := f.saved[n]
			if !ok {
				continue
			}
			label := map[string]string{"five_hour": "session", "seven_day": "week (all models)"}[n]
			s += fmt.Sprintf("Current %s: %g%% used", label, r.pct)
			if r.reset != nil {
				s += " · resets " + time.Unix(int64(*r.reset), 0).In(loc).Format("Jan 2, 3:04pm") + " (Asia/Saigon)"
			}
			s += "\n"
		}
		b, _ := json.Marshal(map[string]string{"result": s})
		return string(b), "", nil
	}
	return f
}

func (f *fakeClaude) store(t float64) {
	f.saved, f.savedT = f.server, t
	use := map[string]interface{}{}
	for n, r := range f.saved {
		use[n] = map[string]interface{}{"utilization": r.pct}
	}
	b, _ := json.Marshal(map[string]interface{}{"cachedUsageUtilization": map[string]interface{}{"fetchedAtMs": t * 1000, "utilization": use}})
	os.WriteFile(filepath.Join(f.home, ".claude.json"), b, 0o600)
}

func (f *fakeClaude) check(t *testing.T, what string, week, age float64, waiting bool) {
	t.Helper()
	w := f.st.Windows["seven_day"]
	if w == nil || w.Pct != week || f.t-w.At != age || (f.st.Want > 0) != waiting {
		t.Fatalf("%s: %+v tuổi %v chờ %v", what, w, f.t-w.At, f.st.Want > 0)
	}
}

func TestResetGiuaChuKy(t *testing.T) {
	f := newFake(t)
	f.poll(false)
	f.check(t, "lần đầu", 99, 10, false)
	if fmt.Sprint(f.alerts) != "[seven_day99]" {
		t.Fatal(f.alerts)
	}
	f.server, f.busy = map[string]reading{"five_hour": {0, nil}, "seven_day": {0, p(at("2026-12-30 08:00"))}}, true
	f.t += 240
	f.poll(true)
	f.check(t, "bấm Làm mới mà Claude Code trả số cũ", 99, 250, true)
	n := f.calls
	f.t += 30
	f.poll(false)
	if f.calls != n {
		t.Fatal("hỏi lại quá sớm")
	}
	f.t += 31
	f.poll(false)
	if f.calls != n+1 {
		t.Fatal("không tự hỏi lại sau 1 phút")
	}
	f.busy = false
	f.t += 60
	f.poll(false)
	f.check(t, "có số mới", 0, 0, false)
	if w := f.st.Windows["five_hour"]; w.ResetsAt != nil || w.Pct != 0 {
		t.Fatalf("%+v", w)
	}
	f.server = map[string]reading{"five_hour": {20, p(at("2026-12-25 19:50"))}, "seven_day": {81, p(at("2026-12-30 08:00"))}}
	f.t += 301
	f.poll(false)
	if len(f.alerts) != 2 || f.alerts[1] != "seven_day81" {
		t.Fatal("sau Reset phải báo lại từ đầu: ", f.alerts)
	}
	f.t += 301
	f.poll(false)
	if len(f.alerts) != 2 {
		t.Fatal("báo trùng: ", f.alerts)
	}
}

func TestDongHoMayBiChinhLai(t *testing.T) {
	f := newFake(t)
	f.t += 7 * 3600 // máy đang chạy nhanh 7 giờ
	f.poll(false)
	f.t -= 7*3600 - 60
	f.server = map[string]reading{"five_hour": {8, p(at("2026-12-25 19:20"))}, "seven_day": {42, p(at("2026-12-30 08:00"))}}
	f.store(f.t - 5)
	if d := f.cooldown(); d != 0 {
		t.Fatal("chờ theo giờ cũ: ", d)
	}
	f.poll(false)
	f.check(t, "giờ máy lùi lại", 42, 5, false)
	if d := f.cooldown(); d != 5*time.Second {
		t.Fatal(d)
	}
	if _, _, _, waiting := f.current(); waiting {
		t.Fatal("không ai bấm Làm mới mà báo đang chờ")
	}
}

func TestFileCaiDat(t *testing.T) {
	f := newFake(t)
	normal := config{defaultAlerts, pollEvery, readEvery}
	if c := f.config(); !reflect.DeepEqual(c, normal) || !isFile(f.path("config.json")) {
		t.Fatalf("chưa có file: %+v", c)
	}
	made, _ := os.ReadFile(f.path("config.json"))
	for text, want := range map[string]config{
		string(made): normal, // file app tạo sẵn phải đúng số mặc định
		`{"alerts": [50, 80, 95], "limits_seconds": 600, "tokens_seconds": 60}`: {[]float64{50, 80, 95}, 600, 60},
		`{"alerts": [], "limits_seconds": 1, "tokens_seconds": 1}`:              {[]float64{}, 30, 5},
		`{"alerts": [50], "limits_seconds": "600"}`:                             {[]float64{50}, pollEvery, readEvery},
		`{"alerts": [50, 80, 95],}`:                                             normal, // dư dấu phẩy
		``:                                                                      normal,
	} {
		os.WriteFile(f.path("config.json"), []byte(text), 0o600)
		if c := f.config(); !reflect.DeepEqual(c, want) {
			t.Errorf("%s: %+v, đúng ra %+v", text, c, want)
		}
	}
	for limit, first := range map[string]float64{"45": 45, "30": 30, "300": 300} {
		f = newFake(t)
		os.WriteFile(f.path("config.json"), []byte(`{"limits_seconds": `+limit+`}`), 0o600)
		f.poll(false)
		f.t += first - 1
		f.poll(false)
		early := f.calls
		f.t++
		f.poll(false)
		if early != 1 || f.calls != 2 {
			t.Errorf("mỗi %s giây: gọi %d rồi %d lần", limit, early, f.calls)
		}
	}
}

func TestCauHinhMocCanhBao(t *testing.T) {
	f := newFake(t)
	os.WriteFile(f.path("config.json"), []byte(`{"alerts": []}`), 0o600)
	f.poll(false)
	if len(f.alerts) != 0 {
		t.Fatal(f.alerts)
	}
	f = newFake(t)
	os.WriteFile(f.path("config.json"), []byte("\ufeff{\"alerts\": [5]}"), 0o600) // Notepad hay thêm BOM
	f.poll(false)
	if len(f.alerts) != 2 {
		t.Fatal(f.alerts)
	}
	// đã báo mốc 95 mà người dùng không thấy, họ đổi mốc để thử thì phải hiện lại
	f = newFake(t)
	f.poll(false)
	for i, step := range []struct {
		alerts string
		want   int
	}{{"[80, 95]", 1}, {"[1]", 3}, {"[1]", 3}, {"[80, 95]", 4}, {"[80, 95]", 4}} {
		os.WriteFile(f.path("config.json"), []byte(`{"alerts": `+step.alerts+`}`), 0o600)
		f.t += 6
		f.poll(true)
		if len(f.alerts) != step.want {
			t.Fatalf("bước %d: %v", i, f.alerts)
		}
	}
}

func TestCacLoaiTaiKhoan(t *testing.T) {
	reply := func(usage, status string) func(string, time.Duration, ...string) (string, string, error) {
		return func(_ string, _ time.Duration, a ...string) (string, string, error) {
			if a[0] == "auth" {
				return status, "", nil
			}
			b, _ := json.Marshal(map[string]string{"result": usage})
			return string(b), "", nil
		}
	}
	none := "Estimated cost:        $0.0000\nTotal duration (API):  0s"
	for _, c := range []struct{ name, usage, status, note string }{
		{"chưa đăng nhập", none, `{"loggedIn": false}`, "login"},
		{"gói Free", none, `{"loggedIn": true}`, "no_data"},
		{"bản cũ báo chữ", "Not logged in · Please run /login", "", "login"},
		{"gói Ultra", "Current week (all models): 7% used · resets Dec 30, 8am (Asia/Saigon)\nCurrent week (Fable): 0% used", "", ""},
	} {
		f := newFake(t)
		os.Remove(filepath.Join(f.home, ".claude.json"))
		f.run = reply(c.usage, c.status)
		f.st.Windows["five_hour"] = &window{Pct: 5}
		f.poll(false)
		if f.st.Note != c.note {
			t.Errorf("%s: %q", c.name, f.st.Note)
		}
		if c.name == "gói Ultra" && (f.st.Windows["five_hour"] != nil || f.st.Windows["seven_day"].Pct != 7) {
			t.Errorf("%+v", f.st.Windows)
		}
	}
	f := newFake(t)
	f.find = func() []string { return nil }
	f.poll(false)
	if f.st.Note != "no_cli" {
		t.Error(f.st.Note)
	}
	// lệnh /usage không in % nhưng Claude Code vẫn lưu số
	f = newFake(t)
	f.run = reply(none, `{"loggedIn": true}`)
	os.WriteFile(filepath.Join(f.home, ".claude.json"), []byte(fmt.Sprintf(`{"cachedUsageUtilization":{"fetchedAtMs":%f,"utilization":{"five_hour":{"utilization":42,"resets_at":"2026-12-25T12:20:00.123+00:00"},"seven_day":null}}}`, (f.t-600)*1000)), 0o600)
	f.poll(false)
	if w := f.st.Windows["five_hour"]; f.st.Note != "" || w == nil || w.Pct != 42 || *w.ResetsAt != at("2026-12-25 19:20") || f.t-w.At != 600 {
		t.Errorf("%q %+v", f.st.Note, w)
	}
}

func TestDocGioReset(t *testing.T) {
	now := at("2026-12-22 11:13")
	for s, want := range map[string]string{
		"resets Dec 22, 11:50am (Asia/Saigon)": "2026-12-22 11:50", "resets 11:50am (Asia/Saigon)": "2026-12-22 11:50",
		"resets Dec 23, 8am (Asia/Saigon)": "2026-12-23 08:00", "resets Jan 2, 12am (Asia/Saigon)": "2027-01-02 00:00",
		"resets 9am (Asia/Saigon)": "2026-12-23 09:00", "resets Dec 22 at 4:50am (UTC)": "2026-12-22 11:50",
		"resets Dec 23, 2026, 8am (Asia/Saigon)": "2026-12-23 08:00"} {
		if got := parseReset(s, now); got == nil || *got != at(want) {
			t.Errorf("%s: %v, đúng ra %v", s, got, want)
		}
	}
	if parseReset("", now) != nil {
		t.Error("không có giờ thì phải trống")
	}
}

func TestToken(t *testing.T) {
	f := newFake(t)
	dir := filepath.Join(f.home, ".claude", "projects")
	os.MkdirAll(filepath.Join(dir, "a", "s1", "subagents"), 0o755)
	os.MkdirAll(filepath.Join(dir, "b"), 0o755)
	line := func(id, cwd, model string, daysAgo, in, out, cw, cr int) string {
		b, _ := json.Marshal(map[string]interface{}{"type": "assistant", "cwd": cwd, "requestId": "r" + id, "uuid": id,
			"timestamp": time.Unix(int64(f.t), 0).UTC().AddDate(0, 0, -daysAgo).Format("2006-01-02T15:04:05.000Z"),
			"message": map[string]interface{}{"id": "m" + id, "model": model, "usage": map[string]int{"input_tokens": in, "output_tokens": out,
				"cache_creation_input_tokens": cw, "cache_read_input_tokens": cr}}})
		return string(b) + "\n"
	}
	A, B, o := `C:\Users\t\x\api`, `D:\y\api`, "claude-opus-5-6"
	log := func(name, s string) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		os.WriteFile(path, []byte(s), 0o600)
		tm := time.Unix(int64(f.t), 0)
		os.Chtimes(path, tm, tm)
	}
	log("a/s1.jsonl", `{"type":"user","cwd":"C:\\Users\\t\\x\\api"}`+"\nhỏng\n"+line("1", A, o, 0, 10, 5, 100, 1000)+line("1", A, o, 0, 10, 50, 100, 1000)+
		line("2", A, "claude-haiku-4-5-20251001", 3, 1, 1, 0, 0)+line("3", A, "<synthetic>", 0, 0, 999, 0, 0)+line("9", A, o, 45, 0, 7777, 0, 0))
	log("a/s1/subagents/z.jsonl", line("4", A, "claude-sonnet-5-6", 0, 0, 40, 0, 0))
	half := line("1", B, o, 0, 10, 50, 100, 1000) + line("5", B, o, 10, 0, 1000, 0, 0) + strings.TrimSpace(line("6", B, o, 0, 0, 5, 0, 0))
	log("b/s2.jsonl", half)
	k := f.tokens()
	if k.Spans["today"].N != 200 || k.Spans["week"].N != 202 || k.Spans["month"].N != 1202 || k.Spans["today"].C != 1000 || !k.Has || len(k.Days) != 14 {
		t.Fatalf("%+v %+v %+v", k.Spans["today"], k.Spans["week"], k.Spans["month"])
	}
	if k.Days[13].N != 200 || k.Days[10].N != 2 || k.Days[3].N != 1000 {
		t.Fatalf("%+v", k.Days)
	}
	if r := k.Spans["month"].Projects; r[0].Name != "y/api" || r[1].Name != "x/api" {
		t.Fatalf("%+v", r)
	}
	if r := k.Spans["week"].Models; len(r) != 3 || r[0].Name != "Opus 5.6" || r[1].Name != "Sonnet 5.6" || r[2].Name != "Haiku 4.5" {
		t.Fatalf("%+v", r)
	}
	log("b/s2.jsonl", half+"\n") // dòng đang ghi dở nay đã xong
	again := newEngine(f.home, f.data)
	again.now = f.now
	if n := again.tokens().Spans["today"].N; n != 205 {
		t.Fatal("đọc tiếp từ cache sai: ", n)
	}
	empty := newFake(t)
	if empty.tokens().Has {
		t.Fatal("không có log mà vẫn hiện token")
	}
}

// Trên Windows, bản cài bằng npm là file .cmd, nằm trong thư mục có thể có dấu cách và chữ có dấu.
func TestGoiLenhThatTrenWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("chỉ chạy trên Windows")
	}
	f := newFake(t)
	exe := filepath.Join(f.home, "Nguyễn Văn A", "npm", "claude.cmd")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte(strings.Join([]string{"@echo off", `if not "%ANTHROPIC_API_KEY%"=="" echo {"result":"key"}& exit /b 0`,
		"echo %* | findstr safe-mode >nul && (echo error: unknown option 1>&2 & exit /b 1)",
		`echo {"result":"Current session: 34%% used - resets 11:50pm (Asia/Saigon)"}`, "exit /b 3", ""}, "\r\n")), 0o755)
	os.WriteFile(f.path("claude-path"), []byte("\ufeff"+strings.TrimSuffix(exe, ".cmd")+".ps1\r\n"), 0o600)
	t.Setenv("ANTHROPIC_API_KEY", "x")
	f.find, f.run = f.findClaude, f.runCmd
	os.Remove(filepath.Join(f.home, ".claude.json"))
	f.poll(false)
	if w := f.st.Windows["five_hour"]; w == nil || w.Pct != 34 || w.ResetsAt == nil || f.st.Exe != exe {
		t.Fatalf("%+v %v", f.st, f.findClaude())
	}
}

func TestGoiLenhThat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("dùng script bash")
	}
	f := newFake(t)
	exe := filepath.Join(f.home, ".local", "bin", "claude")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("#!/bin/bash\n[ -n \"$ANTHROPIC_API_KEY\" ] && echo '{\"result\":\"key\"}' && exit\ncase \"$*\" in *safe-mode*) echo 'error: unknown option' >&2; exit 1;; esac\necho '{\"result\":\"Current session: 34% used · resets 11:50pm (Asia/Saigon)\"}'\nexit 3\n"), 0o755)
	t.Setenv("ANTHROPIC_API_KEY", "x")
	f.find, f.run = f.findClaude, f.runCmd
	os.Remove(filepath.Join(f.home, ".claude.json"))
	f.poll(false)
	if w := f.st.Windows["five_hour"]; w == nil || w.Pct != 34 || f.st.Exe != exe {
		t.Fatalf("%+v", f.st)
	}
	os.WriteFile(f.path("claude-path"), []byte("\ufeff"+exe+"\r\n"), 0o600)
	if l := f.findClaude(); l[0] != exe {
		t.Fatal(l)
	}
	if _, _, err := f.runCmd(filepath.Join(f.home, "khong-co"), time.Second); err == nil {
		t.Fatal("phải báo lỗi")
	}
}
