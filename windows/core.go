// Kim Xăng Cờ Lao cho Windows: phần xử lý dữ liệu, không dính tới giao diện.
// Token đọc từ log trên máy, % hạn mức hỏi chính Claude Code (claude -p "/usage", không tốn quota).
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Windows không có sẵn danh sách múi giờ
)

const (
	minGap    = 5.0   // bấm Làm mới liên tục thì mỗi lần hỏi cũng cách nhau chừng này giây
	pollEvery = 300.0 // bao nhiêu giây hỏi lại hạn mức 1 lần, đổi được trong config.json
	readEvery = 30.0  // bao nhiêu giây đọc lại log token 1 lần, đổi được trong config.json
	retryFor  = 900.0 // bấm Làm mới mà chưa có số mới: hỏi lại mỗi phút, tối đa 15 phút
	keepDays  = 30
	topRows   = 8
)

var defaultAlerts = []float64{80, 95} // báo khi chạm các mốc % này, đổi được trong config.json

// ---------- dữ liệu lưu trên máy ----------

type window struct {
	Pct      float64  `json:"pct"`
	ResetsAt *float64 `json:"resets_at"`
	At       float64  `json:"at"` // lúc Claude Code thật sự lấy số này về
}

func (w *window) expired(now float64) bool {
	return w != nil && w.ResetsAt != nil && *w.ResetsAt <= now
}

type alerted struct {
	ResetsAt float64 `json:"resets_at"`
	Level    float64 `json:"level"`
}

type limits struct {
	Windows  map[string]*window  `json:"windows"`
	Alerted  map[string]*alerted `json:"alerted"`
	Marks    []float64           `json:"marks"` // các mốc báo lúc tính Alerted
	PolledAt float64             `json:"polled_at"`
	Want     float64             `json:"want"` // lần bấm Làm mới chưa được đáp ứng
	Note     string              `json:"note"`
	Exe      string              `json:"exe"`
}

type engine struct {
	home, data string
	now        func() float64
	notify     func(name string, pct int, reset float64)
	find       func() []string
	run        func(exe string, timeout time.Duration, args ...string) (string, string, error)

	mu    sync.Mutex
	st    limits
	cache map[string]*logFile
	dirty bool
}

func newEngine(home, data string) *engine {
	e := &engine{home: home, data: data}
	e.now = func() float64 { return float64(time.Now().UnixNano()) / 1e9 }
	e.notify = func(string, int, float64) {}
	e.find = e.findClaude
	e.run = e.runCmd
	os.MkdirAll(data, 0o755)
	loadJSON(e.path("limits.json"), &e.st)
	if e.st.Windows == nil {
		e.st.Windows = map[string]*window{}
	}
	if e.st.Alerted == nil {
		e.st.Alerted = map[string]*alerted{}
	}
	loadJSON(e.path("cache.json"), &e.cache)
	if e.cache == nil {
		e.cache = map[string]*logFile{}
	}
	return e
}

func (e *engine) path(name string) string { return filepath.Join(e.data, name) }

func readText(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
}

func loadJSON(path string, v interface{}) {
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), v)
	}
}

func saveJSON(path string, v interface{}) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, path)
	}
}

// config là file cài đặt cho người dùng sửa, cách sửa ghi trong README.
type config struct {
	Alerts        []float64 `json:"alerts"`
	LimitsSeconds float64   `json:"limits_seconds"`
	TokensSeconds float64   `json:"tokens_seconds"`
}

// xuống dòng kiểu Windows, vì người dùng mở bằng Notepad
const configFile = "{\r\n  \"alerts\": [80, 95],\r\n  \"limits_seconds\": 300,\r\n  \"tokens_seconds\": 30\r\n}\r\n"

// config đọc lại file mỗi lần gọi nên sửa xong không cần mở lại app. Chưa có file thì tạo sẵn.
func (e *engine) config() config {
	var c config
	if p := e.path("config.json"); isFile(p) {
		loadJSON(p, &c)
	} else {
		os.WriteFile(p, []byte(configFile), 0o600)
	}
	if c.Alerts == nil {
		c.Alerts = defaultAlerts
	}
	fix := func(v *float64, least, normal float64) {
		if *v == 0 {
			*v = normal
		}
		*v = math.Max(*v, least)
	}
	fix(&c.LimitsSeconds, 30, pollEvery)
	fix(&c.TokensSeconds, 5, readEvery)
	return c
}

// ---------- gọi Claude Code ----------

var errStart = errors.New("không chạy được")

func (e *engine) runCmd(exe string, timeout time.Duration, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, exe, args...)
	c.Dir = e.data
	c.WaitDelay = 3 * time.Second
	// Có biến này thì Claude Code dùng API key thay cho gói đang đăng nhập, sẽ không có hạn mức.
	for _, kv := range os.Environ() {
		if k := strings.ToUpper(strings.SplitN(kv, "=", 2)[0]); k != "ANTHROPIC_API_KEY" && k != "ANTHROPIC_AUTH_TOKEN" {
			c.Env = append(c.Env, kv)
		}
	}
	hideConsole(c)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err := c.Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || (err != nil && !errors.As(err, &exit)) {
		return "", "", errStart
	}
	return out.String(), errb.String(), nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func newest(pattern string) string {
	hits, _ := filepath.Glob(pattern)
	best, at := "", time.Time{}
	for _, p := range hits {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && (best == "" || st.ModTime().After(at)) {
			best, at = p, st.ModTime()
		}
	}
	return best
}

func (e *engine) findClaude() []string {
	roam, local := os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
	saved := readText(e.path("claude-path")) // install.ps1 ghi, theo PATH của người dùng
	if strings.EqualFold(filepath.Ext(saved), ".ps1") {
		saved = saved[:len(saved)-4] + ".cmd" // npm tạo cả hai, .ps1 thì không gọi thẳng được
	}
	list := []string{saved, filepath.Join(e.home, ".local", "bin", "claude"+exeExt)}
	if p, err := exec.LookPath("claude"); err == nil {
		list = append(list, p)
	}
	if local != "" {
		list = append(list,
			filepath.Join(local, "Microsoft", "WinGet", "Links", "claude.exe"),
			newest(filepath.Join(local, "Microsoft", "WinGet", "Packages", "Anthropic.ClaudeCode*", "claude.exe")),
			newest(filepath.Join(local, "Packages", "Claude_*", "LocalCache", "Roaming", "Claude", "claude-code", "*", "claude.exe")))
	}
	if roam != "" {
		list = append(list, filepath.Join(roam, "npm", "claude.cmd"),
			newest(filepath.Join(roam, "Claude", "claude-code", "*", "claude.exe")))
	}
	for _, ed := range []string{".vscode", ".cursor"} {
		list = append(list, newest(filepath.Join(e.home, ed, "extensions", "anthropic.claude-code-*", "resources", "native-binary", "claude"+exeExt)))
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range list {
		if k := strings.ToLower(p); p != "" && !seen[k] && isFile(p) {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// signedOut chỉ đúng khi Claude Code nói rõ là chưa đăng nhập.
func (e *engine) signedOut(exe string) bool {
	out, _, err := e.run(exe, 20*time.Second, "auth", "status")
	if err != nil {
		return false
	}
	var r struct {
		LoggedIn *bool `json:"loggedIn"`
	}
	return json.Unmarshal([]byte(out), &r) == nil && r.LoggedIn != nil && !*r.LoggedIn
}

type reading struct {
	pct   float64
	reset *float64
}

var (
	usageLine = regexp.MustCompile(`(?i)^\W*Current (session|week \(all models\)|week):?\s+(\d+(?:\.\d+)?)% used(.*)`)
	resetText = regexp.MustCompile(`(?i)(?:([A-Za-z]{3})[a-z]* (\d{1,2})(?:, (\d{4}))?(?:,| at)? )?(\d{1,2})(?::(\d\d))? ?([ap]m)(?: \((.+?)\))?`)
	loginText = regexp.MustCompile(`(?i)not logged in|/login`)
	months    = "jan feb mar apr may jun jul aug sep oct nov dec"
)

// parseReset đọc "Aug 25, 2:29pm (Asia/Saigon)" hay "8pm (...)".
func parseReset(s string, now float64) *float64 {
	m := resetText.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	loc := time.Local
	if m[7] != "" {
		if l, err := time.LoadLocation(m[7]); err == nil {
			loc = l
		}
	}
	ref := time.Unix(int64(now), 0).In(loc)
	hour, _ := strconv.Atoi(m[4])
	min, _ := strconv.Atoi(m[5])
	hour %= 12
	if strings.EqualFold(m[6], "pm") {
		hour += 12
	}
	if m[1] == "" {
		t := time.Date(ref.Year(), ref.Month(), ref.Day(), hour, min, 0, 0, loc)
		if !t.After(ref) {
			t = t.AddDate(0, 0, 1)
		}
		v := float64(t.Unix())
		return &v
	}
	i := strings.Index(months, strings.ToLower(m[1]))
	if i < 0 || i%4 != 0 {
		return nil
	}
	day, _ := strconv.Atoi(m[2])
	years := []int{ref.Year() - 1, ref.Year(), ref.Year() + 1}
	if m[3] != "" {
		y, _ := strconv.Atoi(m[3])
		years = []int{y}
	}
	var best *float64
	for _, y := range years {
		t := time.Date(y, time.Month(i/4+1), day, hour, min, 0, 0, loc)
		v := float64(t.Unix())
		if t.Day() == day && (best == nil || math.Abs(v-now) < math.Abs(*best-now)) {
			best = &v
		}
	}
	return best
}

func parseUsage(text string, now float64) map[string]reading {
	out := map[string]reading{}
	for _, line := range strings.Split(text, "\n") {
		m := usageLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		name := "seven_day"
		if strings.EqualFold(m[1], "session") {
			name = "five_hour"
		}
		pct, _ := strconv.ParseFloat(m[2], 64)
		out[name] = reading{pct, parseReset(m[3], now)}
	}
	return out
}

func (e *engine) ask(exe string, now float64) (map[string]reading, string) {
	base := []string{"-p", "/usage", "--output-format", "json"}
	text, errText := "", ""
	// bản cũ chưa có 2 cờ sau thì gọi lại không cờ
	for _, extra := range [][]string{{"--safe-mode", "--no-session-persistence"}, nil} {
		out, eo, err := e.run(exe, 40*time.Second, append(append([]string{}, base...), extra...)...)
		if err != nil {
			return nil, "failed"
		}
		text, errText = out, eo
		var r struct {
			Result string `json:"result"`
		}
		if json.Unmarshal([]byte(out), &r) == nil {
			text = r.Result
		}
		if got := parseUsage(text, now); len(got) > 0 {
			return got, ""
		}
		if !strings.Contains(eo, "unknown option") {
			break
		}
	}
	if loginText.MatchString(text+errText) || e.signedOut(exe) {
		return nil, "login"
	}
	return nil, "no_data"
}

// ---------- số Claude Code lưu sẵn ----------

type snapshot struct {
	at   float64
	vals map[string]reading
}

// saved đọc đúng một mục trong .claude.json: số hạn mức lưu lần gần nhất và giờ lưu.
func (e *engine) saved() *snapshot {
	var f struct {
		C struct {
			At  float64                    `json:"fetchedAtMs"`
			Use map[string]json.RawMessage `json:"utilization"`
		} `json:"cachedUsageUtilization"`
	}
	loadJSON(filepath.Join(e.home, ".claude.json"), &f)
	if f.C.At == 0 || f.C.Use == nil {
		return nil
	}
	s := &snapshot{at: f.C.At / 1000, vals: map[string]reading{}}
	for _, name := range []string{"five_hour", "seven_day"} {
		var w struct {
			U     *float64    `json:"utilization"`
			Reset interface{} `json:"resets_at"`
		}
		if json.Unmarshal(f.C.Use[name], &w) != nil || w.U == nil {
			continue
		}
		r := reading{pct: *w.U}
		switch v := w.Reset.(type) {
		case string:
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				x := float64(t.Unix())
				r.reset = &x
			}
		case float64:
			r.reset = &v
		}
		s.vals[name] = r
	}
	return s
}

// takenAt: Claude Code hay trả lời bằng số nó lưu sẵn (tới 1 giờ) mà không nói gì.
func (e *engine) takenAt(got map[string]reading, now float64) float64 {
	s := e.saved()
	if s == nil {
		return now
	}
	for name, r := range got {
		if v, ok := s.vals[name]; ok && math.Abs(v.pct-r.pct) >= 1 {
			return now // khác số lưu sẵn, tức là số mới
		}
	}
	return math.Min(s.at, now)
}

// ---------- hạn mức ----------

func (e *engine) put(name string, r reading, now, at float64) {
	if old := e.st.Windows[name]; old != nil && at < old.At && old.At <= now {
		return // đang có số mới hơn, đừng ghi đè bằng số cũ
	}
	e.st.Windows[name] = &window{Pct: r.pct, ResetsAt: r.reset, At: at}
	if r.reset == nil || *r.reset <= now {
		return
	}
	done, hit := 0.0, 0.0
	if last := e.st.Alerted[name]; last != nil && math.Abs(last.ResetsAt-*r.reset) < 120 {
		done = last.Level // lệch vài giây vẫn coi là cùng chu kỳ
	}
	for _, a := range e.st.Marks {
		if r.pct >= a && a > hit {
			hit = a
		}
	}
	if hit != done { // hit < done: vừa dùng Reset giữa chu kỳ, lần sau chạm mốc phải báo lại
		e.st.Alerted[name] = &alerted{*r.reset, hit}
	}
	if hit > done {
		e.notify(name, int(r.pct), *r.reset)
	}
}

func (e *engine) poll(force bool) {
	now := e.now()
	e.mu.Lock()
	want := e.st.Want
	if force {
		want = now
	}
	waiting := now-want > 0 && now-want < retryFor
	expired := false
	for _, w := range e.st.Windows {
		expired = expired || w.expired(now)
	}
	wait := e.config().LimitsSeconds
	if force {
		wait = minGap
	} else if expired || waiting || e.st.Note == "login" || e.st.Note == "no_cli" {
		wait = math.Min(wait, 60)
	}
	// PolledAt ở tương lai: đồng hồ máy vừa bị chỉnh lại, đừng chờ theo giờ cũ
	due, prefer := now-e.st.PolledAt >= wait || e.st.PolledAt > now, e.st.Exe
	if !due && force {
		e.st.Want = want
		saveJSON(e.path("limits.json"), e.st)
	}
	e.mu.Unlock()
	if !due {
		return
	}
	var got map[string]reading
	note, exe := "no_cli", ""
	list := e.find()
	sort.SliceStable(list, func(i, j int) bool { return list[i] == prefer && list[j] != prefer })
	for _, exe = range list {
		if got, note = e.ask(exe, now); len(got) > 0 {
			break
		}
	}
	at := 0.0
	if len(got) > 0 {
		at = e.takenAt(got, math.Max(now, e.now()))
	} else if note == "no_data" {
		// vài bản Claude Code không in % ở lệnh này nhưng vẫn lưu số
		if s := e.saved(); s != nil && now-s.at < 3600 && len(s.vals) > 0 {
			got, note, at = s.vals, "", s.at
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.PolledAt, e.st.Note, e.st.Want = now, note, want
	if at >= want || note != "" || now-want >= retryFor {
		e.st.Want = 0
	}
	if len(got) > 0 {
		e.st.Exe = exe
		if m := e.config().Alerts; fmt.Sprint(m) != fmt.Sprint(e.st.Marks) {
			e.st.Alerted, e.st.Marks = map[string]*alerted{}, m // vừa đổi mốc thì báo lại theo mốc mới
		}
		if _, ok := got["five_hour"]; !ok {
			delete(e.st.Windows, "five_hour") // gói Ultra không có hạn mức 5 giờ
		}
		for name, r := range got {
			e.put(name, r, now, at)
		}
	}
	saveJSON(e.path("limits.json"), e.st)
}

// cooldown: còn bao lâu nữa mới được hỏi tiếp, kể cả khi bấm Làm mới.
func (e *engine) cooldown() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	left := minGap - (e.now() - e.st.PolledAt)
	if left < 0 || left > minGap {
		return 0
	}
	return time.Duration(left * float64(time.Second))
}

// current: bản sao số liệu cho giao diện.
func (e *engine) current() (five, week *window, note string, waiting bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	cp := func(name string) *window {
		if w := e.st.Windows[name]; w != nil {
			c := *w
			return &c
		}
		return nil
	}
	waited := e.now() - e.st.Want
	return cp("five_hour"), cp("seven_day"), e.st.Note, waited >= 0 && waited < retryFor
}

// ---------- token ----------

type logFile struct {
	Offset int64             `json:"offset"`
	Cwd    string            `json:"cwd"`
	Rec    map[string]record `json:"rec"`
}

type record struct {
	T int64  `json:"t"`
	M string `json:"m"`
	N int64  `json:"n"` // input + output + ghi cache
	C int64  `json:"c"` // đọc lại từ cache
}

// readLog đọc phần log mới thêm kể từ lần trước. Mỗi response bị ghi lặp nhiều dòng
// nên gộp theo message.id + requestId.
func readLog(path string, size int64, f *logFile) (*logFile, bool) {
	if f == nil || size < f.Offset {
		f = &logFile{}
	}
	if f.Rec == nil {
		f.Rec = map[string]record{}
	}
	if size == f.Offset {
		return f, false
	}
	fh, err := os.Open(path)
	if err != nil {
		return f, false
	}
	defer fh.Close()
	if _, err := fh.Seek(f.Offset, io.SeekStart); err != nil {
		return f, false
	}
	r := bufio.NewReaderSize(fh, 1<<20)
	changed := false
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return f, changed // hết file, hoặc dòng đang ghi dở thì để lần sau
		}
		f.Offset += int64(len(line))
		changed = true
		if f.Cwd != "" && !bytes.Contains(line, []byte(`"usage"`)) {
			continue
		}
		var d struct {
			Type, Cwd, Timestamp, RequestID, UUID string
			Message                               json.RawMessage
		}
		if json.Unmarshal(line, &d) != nil {
			continue
		}
		if f.Cwd == "" {
			f.Cwd = d.Cwd
		}
		if d.Type != "assistant" {
			continue
		}
		var m struct {
			ID, Model string
			Usage     *struct {
				In  int64 `json:"input_tokens"`
				Out int64 `json:"output_tokens"`
				CW  int64 `json:"cache_creation_input_tokens"`
				CR  int64 `json:"cache_read_input_tokens"`
			}
		}
		if json.Unmarshal(d.Message, &m) != nil || m.Usage == nil || m.Model == "<synthetic>" {
			continue
		}
		t, err := time.Parse(time.RFC3339, d.Timestamp)
		if err != nil {
			continue
		}
		id := m.ID
		if id == "" {
			id = d.UUID
		}
		key := id + "|" + d.RequestID
		n := record{t.Unix(), m.Model, m.Usage.In + m.Usage.Out + m.Usage.CW, m.Usage.CR}
		if old, ok := f.Rec[key]; ok {
			n.T = old.T
			if old.N > n.N {
				n.N = old.N
			}
			if old.C > n.C {
				n.C = old.C
			}
		}
		f.Rec[key] = n
	}
}

func (e *engine) collect() {
	now, next := e.now(), map[string]*logFile{}
	filepath.Walk(filepath.Join(e.home, ".claude", "projects"), func(p string, st os.FileInfo, err error) error {
		if err != nil || st.IsDir() || !strings.EqualFold(filepath.Ext(p), ".jsonl") {
			return nil
		}
		if float64(st.ModTime().Unix()) < now-(keepDays+1)*86400 {
			return nil
		}
		f, changed := readLog(p, st.Size(), e.cache[p])
		next[p] = f
		e.dirty = e.dirty || changed
		return nil
	})
	e.dirty = e.dirty || len(next) != len(e.cache)
	e.cache = next
	if e.dirty {
		saveJSON(e.path("cache.json"), e.cache)
		e.dirty = false
	}
}

type row struct {
	ID, Name string
	N        int64
	More     int // > 0: dòng gộp "Còn lại (n)"
}

type span struct {
	N, C             int64
	Projects, Models []row
}

type day struct {
	T    time.Time
	N, C int64
}

type tokens struct {
	Has   bool
	Days  []day
	Spans map[string]*span
}

func baseName(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	return p[strings.LastIndex(p, "/")+1:]
}

func modelName(m string) string {
	parts := strings.Split(strings.Replace(m, "claude-", "", 1), "-")
	var words, nums []string
	for i, p := range parts {
		if _, err := strconv.Atoi(p); err != nil {
			if p != "" {
				p = strings.ToUpper(p[:1]) + p[1:]
			}
			words = append(words, p)
		} else if !(i == len(parts)-1 && len(p) == 8) { // bỏ ngày phát hành ở cuối
			nums = append(nums, p)
		}
	}
	return strings.TrimSpace(strings.Join(words, " ") + " " + strings.Join(nums, "."))
}

func top(m map[string]int64, name func(string) string) []row {
	var r []row
	for k, v := range m {
		r = append(r, row{ID: k, Name: name(k), N: v})
	}
	sort.Slice(r, func(i, j int) bool { return r[i].N > r[j].N || (r[i].N == r[j].N && r[i].ID < r[j].ID) })
	if len(r) > topRows {
		rest := row{ID: "…", More: len(r) - topRows}
		for _, x := range r[topRows:] {
			rest.N += x.N
		}
		r = append(r[:topRows:topRows], rest)
	}
	return r
}

func dayNumber(t time.Time) int64 {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
}

func (e *engine) tokens() tokens {
	e.collect()
	today := time.Unix(int64(e.now()), 0)
	sizes := map[string]int64{"today": 1, "week": 7, "month": keepDays}
	projects, models := map[string]map[string]int64{}, map[string]map[string]int64{}
	out := tokens{Spans: map[string]*span{}}
	for s := range sizes {
		projects[s], models[s], out.Spans[s] = map[string]int64{}, map[string]int64{}, &span{}
	}
	perDay := map[int64][2]int64{}
	paths := make([]string, 0, len(e.cache))
	for p := range e.cache {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	seen, folders := map[string]bool{}, map[string]map[string]bool{}
	for _, p := range paths {
		f := e.cache[p]
		project := f.Cwd
		if project == "" {
			project = filepath.Base(filepath.Dir(p))
		}
		for key, r := range f.Rec {
			if seen[key] { // session resume chép lại lịch sử
				continue
			}
			seen[key] = true
			n := dayNumber(time.Unix(r.T, 0))
			age := dayNumber(today) - n
			if age < 0 || age >= keepDays {
				continue
			}
			v := perDay[n]
			perDay[n] = [2]int64{v[0] + r.N, v[1] + r.C}
			b := baseName(project)
			if folders[b] == nil {
				folders[b] = map[string]bool{}
			}
			folders[b][project] = true
			for s, size := range sizes {
				if age < size {
					out.Spans[s].N += r.N
					out.Spans[s].C += r.C
					projects[s][project] += r.N
					models[s][modelName(r.M)] += r.N
				}
			}
		}
	}
	short := func(p string) string { // trùng tên thư mục thì thêm thư mục cha
		b := baseName(p)
		if len(folders[b]) > 1 {
			if parent := baseName(strings.TrimSuffix(strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/"), b)); parent != "" {
				return parent + "/" + b
			}
		}
		if b == "" {
			return p
		}
		return b
	}
	for s := range sizes {
		out.Spans[s].Projects = top(projects[s], short)
		out.Spans[s].Models = top(models[s], func(m string) string { return m })
	}
	for i := 13; i >= 0; i-- {
		t := today.AddDate(0, 0, -i)
		v := perDay[dayNumber(t)]
		out.Days = append(out.Days, day{t, v[0], v[1]})
	}
	m := out.Spans["month"]
	out.Has = m.N+m.C > 0
	return out
}
