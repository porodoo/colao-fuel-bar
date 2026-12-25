#!/usr/bin/python3
"""Kim Xăng Cờ Lao: phần xử lý dữ liệu. Token đọc từ log trên máy,
% hạn mức hỏi chính Claude Code (claude -p "/usage", không tốn quota).

  usage.py hook       Claude Code gọi qua statusLine: lưu % hạn mức, bắn cảnh báo
  usage.py scan       App menu bar gọi: in JSON tổng hợp để hiển thị
  usage.py refresh    Như scan nhưng lấy lại hạn mức ngay (nút Làm mới)
  usage.py setup      install.sh gọi: có Claude Code chưa, đăng nhập chưa
  usage.py check      Lấy hạn mức ngay và in ra một dòng, để biết app có chạy được không
  usage.py install    Gắn hook vào ~/.claude/settings.json
  usage.py uninstall  Gỡ hook, trả lại statusLine cũ
"""
import fcntl, json, os, re, subprocess, sys, time
from collections import defaultdict
from datetime import datetime, timedelta
from pathlib import Path
from zoneinfo import ZoneInfo

ALERTS = [80, 95]   # mốc % bắn thông báo, mỗi mốc 1 lần / chu kỳ (notify at these %)
RETRY_FOR = 900     # sau khi bấm Làm mới mà chưa có số mới: hỏi lại mỗi phút, tối đa 15 phút
KEEP_DAYS = 30
POLL_EVERY = 300    # bao nhiêu giây hỏi lại hạn mức 1 lần (seconds between limit checks)

HOME = Path.home()
CLAUDE = HOME / ".claude"
DATA = HOME / ".kim-xang-co-lao"
LANG = DATA / "lang"      # "vi" hoặc "en", app ghi khi bạn bấm VI / EN
LIMITS, CACHE, PREV = DATA / "limits.json", DATA / "cache.json", DATA / "prev-statusline.json"
WINDOWS = ("five_hour", "seven_day")
HOOK_CMD = '/usr/bin/python3 "$HOME/.kim-xang-co-lao/usage.py" hook'
HOOK_MARK = ".kim-xang-co-lao/usage.py"

NOTES = ("no_cli", "failed", "no_data", "login")
TEXT = {
    "vi": {
        "five_hour": "5 giờ", "seven_day": "tuần",
        "alert": "Hạn mức {win} đã dùng {pct}%, reset lúc {when}",
        "when": "%H:%M %d/%m", "day": "%d/%m", "rest": "Còn lại ({n})",
        "no_cli": "Máy chưa có Claude Code. Chạy lại bash install.sh để cài.",
        "failed": "Gọi Claude Code bị lỗi hoặc quá 30 giây",
        "no_data": "Claude Code không trả về hạn mức. Gói Free và API key không có số này.",
        "login": "Chưa đăng nhập Claude. Chạy lại bash install.sh để đăng nhập.",
        "need_cli": "App đọc hạn mức qua Claude Code, mà máy này chưa có. Bạn không cần dùng tới nó, chỉ cần cài sẵn.",
        "paid": "Cần gói Claude trả phí (Pro, Max, Ultra, Team, Enterprise). Gói Free không xem được hạn mức.",
        "checking": "Đang kiểm tra tài khoản Claude…",
        "no_plan": "Tài khoản đang đăng nhập không có hạn mức để đọc (gói Free hoặc API key), nên app chưa được cài.\nCó tài khoản trả phí khác thì đăng nhập lại bằng lệnh dưới đây, rồi chạy lại bash install.sh:\n  \"{exe}\" auth login",
        "ask_install": "Tải và cài từ claude.ai luôn không? [Y/n] ",
        "login_now": "Trình duyệt sắp mở, bạn đăng nhập Claude ở đó. Chỉ cần làm một lần.",
        "check": "Hạn mức đã dùng: {s} (số lấy lúc {at})",
        "bad_json": "settings.json đang lỗi JSON ({err}). File này chưa bị sửa gì, bạn chỉnh cho đúng rồi chạy lại.",
        "hooked": "Đã gắn hook vào ~/.claude/settings.json",
        "unhooked": "Đã gỡ hook khỏi ~/.claude/settings.json",
    },
    "en": {
        "five_hour": "5-hour", "seven_day": "weekly",
        "alert": "{pct}% of your {win} limit used, resets at {when}",
        "when": "%H:%M, %b %-d", "day": "%b %-d", "rest": "Other ({n})",
        "no_cli": "Claude Code isn't on this Mac. Run bash install.sh again to add it.",
        "failed": "Claude Code failed or took over 30 seconds",
        "no_data": "Claude Code returned no limits. The Free plan and API keys don't have them.",
        "login": "Not signed in to Claude. Run bash install.sh again to sign in.",
        "need_cli": "The app reads your limits through Claude Code, which isn't on this Mac. You don't have to use it, it just needs to be installed.",
        "paid": "You need a paid Claude plan (Pro, Max, Ultra, Team or Enterprise). The Free plan doesn't show these limits.",
        "checking": "Checking your Claude account…",
        "no_plan": "The signed-in account has no limits to read (Free plan or API key), so the app wasn't installed.\nIf you have a paid account, sign in with the command below, then run bash install.sh again:\n  \"{exe}\" auth login",
        "ask_install": "Download and install it from claude.ai now? [Y/n] ",
        "login_now": "Your browser is about to open. Sign in to Claude there. You only do this once.",
        "check": "Limits used: {s} (as of {at})",
        "bad_json": "settings.json is not valid JSON ({err}). It was left unchanged. Fix it, then run this again.",
        "hooked": "Added the hook to ~/.claude/settings.json",
        "unhooked": "Removed the hook from ~/.claude/settings.json",
    },
}


def tr(key, **kw):
    try:
        lang = LANG.read_text("utf-8").strip()
    except OSError:
        lang = "en"
    return TEXT.get(lang, TEXT["en"])[key].format(**kw)


def load(path, default):
    try:
        return json.loads(path.read_text("utf-8"))
    except (OSError, ValueError):
        return default


def save(path, obj, **kw):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_name(path.name + ".tmp%d" % os.getpid())
    tmp.write_text(json.dumps(obj, ensure_ascii=False, **kw), "utf-8")
    os.replace(tmp, path)


# ---------- hạn mức ----------

def notify(text):
    script = "display notification %s with title \"Kim Xăng Cờ Lao\" sound name \"Ping\"" % json.dumps(text, ensure_ascii=False)
    try:
        subprocess.Popen(["/usr/bin/osascript", "-e", script], start_new_session=True,
                         stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except OSError:
        pass


def put(st, name, pct, reset, now, at=None):
    """at: lúc Claude Code thật sự lấy số này về, có thể cũ hơn now."""
    at = now if at is None else at
    old = st.setdefault("windows", {}).get(name) or {}
    if at < old.get("at", 0):
        return                                  # đang có số mới hơn, đừng ghi đè bằng số cũ
    st["windows"][name] = {"pct": pct, "resets_at": reset, "at": at}
    if reset is None or reset <= now:
        return
    alerted = st.setdefault("alerted", {})
    last = alerted.get(name) or {}
    # lệch vài giây vẫn coi là cùng chu kỳ
    done = last.get("level", 0) if abs(last.get("resets_at", 0) - reset) < 120 else 0
    hit = max([a for a in ALERTS if pct >= a] or [0])
    if hit < done:                              # vừa dùng Reset giữa chu kỳ: lần sau chạm mốc phải báo lại
        alerted[name] = {"resets_at": reset, "level": hit}
    elif hit > done:
        alerted[name] = {"resets_at": reset, "level": hit}
        when = datetime.fromtimestamp(reset).strftime(tr("when"))
        notify(tr("alert", win=tr(name), pct=int(pct), when=when))


def find_claude():
    """App mở từ Finder không có PATH của shell, nên phải tự tìm."""
    pats = [(HOME, ".local/bin/claude"), (HOME, ".claude/local/claude"),
            (Path("/opt/homebrew/bin"), "claude"), (Path("/usr/local/bin"), "claude"),
            (HOME, ".nvm/versions/node/*/bin/claude"),
            (HOME, "Library/Application Support/Claude/claude-code/*/claude.app/Contents/MacOS/claude"),
            (HOME, "Library/Application Support/Claude/claude-code/*/claude"),
            (HOME, ".vscode/extensions/anthropic.claude-code-*/resources/native-binary/claude"),
            (HOME, ".cursor/extensions/anthropic.claude-code-*/resources/native-binary/claude")]
    out = []
    try:                                        # đường dẫn install.sh tìm thấy trong shell của bạn
        saved = (DATA / "claude-path").read_text("utf-8").strip()
        if saved and os.path.isfile(saved) and os.access(saved, os.X_OK):
            out.append(saved)
    except OSError:
        pass
    for root, pat in pats:
        hits = [p for p in root.glob(pat) if p.is_file() and os.access(p, os.X_OK)]
        if hits:
            out.append(str(max(hits, key=lambda p: p.stat().st_mtime)))
    return list(dict.fromkeys(out))


MONTHS = "jan feb mar apr may jun jul aug sep oct nov dec".split()
RESET = re.compile(r"(?:([A-Za-z]{3})[a-z]* (\d{1,2})(?:, (\d{4}))?(?:,| at)? )?(\d{1,2})(?::(\d\d))? ?([ap]m)(?: \((.+?)\))?", re.I)


def parse_reset(text, now):
    """'Aug 25, 2:29pm (Asia/Saigon)', '8pm (...)': đúng giờ thì không có phút."""
    m = RESET.search(text)
    if not m:
        return None
    mon, day, year, hour, minute, ap, tz = m.groups()
    try:
        zone = ZoneInfo(tz) if tz else None
    except Exception:
        zone = None
    ref = datetime.fromtimestamp(now, zone) if zone else datetime.fromtimestamp(now).astimezone()
    t = ref.replace(hour=int(hour) % 12 + (12 if ap.lower() == "pm" else 0), minute=int(minute or 0),
                    second=0, microsecond=0)
    if not mon:
        return (t if t > ref else t + timedelta(days=1)).timestamp()
    if mon.lower() not in MONTHS:
        return None
    years = [int(year)] if year else [ref.year - 1, ref.year, ref.year + 1]
    opts = []
    for y in years:
        try:
            opts.append(t.replace(year=y, month=MONTHS.index(mon.lower()) + 1, day=int(day)).timestamp())
        except ValueError:
            pass
    return min(opts, key=lambda x: abs(x - now)) if opts else None


def parse_usage(text, now):
    out = {}
    for line in text.splitlines():
        m = re.match(r"\W*Current (session|week \(all models\)|week):?\s+(\d+(?:\.\d+)?)% used(.*)", line, re.I)
        if m:
            name = "five_hour" if m.group(1).lower() == "session" else "seven_day"
            out[name] = [float(m.group(2)), parse_reset(m.group(3), now)]
    return out


def run_env(exe):
    return dict(os.environ, PATH=os.pathsep.join([os.path.dirname(exe), "/opt/homebrew/bin", "/usr/local/bin",
                                                  "/usr/bin", "/bin", "/usr/sbin", "/sbin"]))


def signed_out(exe):
    """True chỉ khi Claude Code nói rõ là chưa đăng nhập (bản cũ không có lệnh này thì coi như không biết)."""
    try:
        r = subprocess.run([exe, "auth", "status"], cwd=str(DATA), env=run_env(exe), stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, timeout=20)
        return json.loads(r.stdout).get("loggedIn") is False
    except (OSError, ValueError, AttributeError, subprocess.TimeoutExpired):
        return False


def ask_claude(exe, now):
    env = run_env(exe)
    base = [exe, "-p", "/usage", "--output-format", "json"]
    # bản cũ chưa có 2 cờ sau thì gọi lại không cờ
    for extra in (["--safe-mode", "--no-session-persistence"], []):
        try:
            r = subprocess.run(base + extra, cwd=str(DATA), env=env, stdin=subprocess.DEVNULL,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=30)
        except (OSError, subprocess.TimeoutExpired):
            return {}, "failed"
        try:
            text = str(json.loads(r.stdout).get("result") or "")
        except (ValueError, AttributeError):
            text = r.stdout
        got = parse_usage(text, now)
        if got:
            return got, None
        if "unknown option" not in r.stderr:
            break
    if re.search(r"not logged in|/login", text + r.stderr, re.I) or signed_out(exe):
        return {}, "login"
    return {}, "no_data"


def taken_at(got, now):
    """Claude Code hay trả lời bằng số nó lưu sẵn (tới 1 giờ) mà không nói gì.
    Giờ lấy thật nằm trong ~/.claude.json, chỉ đọc đúng mục đó."""
    try:
        snap = json.loads((HOME / ".claude.json").read_text("utf-8"))["cachedUsageUtilization"]
        at, use = float(snap["fetchedAtMs"]) / 1000, snap["utilization"]
        for name, (pct, _) in got.items():
            saved = (use.get(name) or {}).get("utilization")
            if saved is not None and abs(float(saved) - pct) >= 1:
                return now                      # khác số lưu sẵn, tức là số mới
        return min(at, now)
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return now                              # bản Claude Code không lưu mục này


def poll_limits(now, force=False):
    st = load(LIMITS, {})
    want = now if force else st.get("want", 0)  # lần bấm Làm mới chưa được đáp ứng
    waiting = 0 < now - want < RETRY_FOR
    old = [w for w in st.get("windows", {}).values() if w["resets_at"] and w["resets_at"] <= now]
    wait = 5 if force else 60 if old or waiting else POLL_EVERY
    due = now - st.get("polled_at", 0) >= wait
    if not due and not force:
        return
    DATA.mkdir(parents=True, exist_ok=True)
    got, note, exe, at = {}, st.get("note"), None, 0
    if due:
        exes, note = find_claude(), "no_cli"
        if st.get("exe") in exes:               # ưu tiên bản lần trước chạy được
            exes.sort(key=lambda e: e != st["exe"])
        for exe in exes:
            got, err = ask_claude(exe, now)
            if got:
                note = None
                break
            note = err
        at = taken_at(got, max(now, time.time())) if got else 0
    with open(DATA / "lock", "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        st = load(LIMITS, {})
        st["want"] = 0 if at >= want or note or now - want >= RETRY_FOR else want
        if due:
            st["polled_at"], st["note"] = now, note
        if got:
            st["exe"] = exe
            if "five_hour" not in got:          # gói Ultra không có hạn mức 5 giờ
                st.get("windows", {}).pop("five_hour", None)
        for name, (pct, reset) in got.items():
            put(st, name, pct, reset, now, at)
        save(LIMITS, st)


def update_limits(data, now):
    """Nhiều session chạy song song, session để không vẫn gửi lại số cũ.
    Nên chỉ nhận số nào KHÁC với lần gửi trước của chính session đó."""
    rate = data.get("rate_limits") or {}
    sid = str(data.get("session_id") or "?")
    DATA.mkdir(parents=True, exist_ok=True)
    with open(DATA / "lock", "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        st = load(LIMITS, {})
        sessions = st.setdefault("sessions", {})
        seen = sessions.pop(sid, {})
        changed = False
        for name in WINDOWS:
            w = rate.get(name) or {}
            pct, reset = w.get("used_percentage"), w.get("resets_at")
            if pct is None or reset is None or seen.get(name) == [pct, reset]:
                continue
            seen[name] = [pct, reset]
            put(st, name, pct, reset, now)
            changed = True
        if changed:
            sessions[sid] = seen
            st["sessions"] = dict(list(sessions.items())[-50:])
            save(LIMITS, st)
    return st


def summary(st):
    now = time.time()
    return " · ".join("%s %d%%" % (tr(name), w["pct"]) for name in WINDOWS
                      for w in [(st.get("windows") or {}).get(name)]
                      if w and (w["resets_at"] is None or w["resets_at"] > now))


def hook():
    raw = sys.stdin.read()
    try:
        data = json.loads(raw)
        st = update_limits(data if isinstance(data, dict) else {}, time.time())
    except Exception as e:                      # không bao giờ làm hỏng status line
        st = {}
        print("kim-xang-co-lao: %s" % e, file=sys.stderr)
    prev = (load(PREV, {}) or {}).get("command")
    if prev:                                    # giữ nguyên status line cũ của bạn
        sys.stdout.flush()
        sys.exit(subprocess.run(prev, shell=True, input=raw, text=True).returncode)
    print(summary(st))


# ---------- token ----------

def parse_new(path, entry):
    """Đọc phần log mới thêm kể từ lần trước. Mỗi response bị ghi lặp nhiều dòng
    nên gộp theo message.id + requestId."""
    size = path.stat().st_size
    if size < entry.get("offset", 0):
        entry = {}
    offset = entry.get("offset", 0)
    rec, cwd = entry.get("rec", {}), entry.get("cwd")
    if size > offset:
        with open(path, "rb") as f:
            f.seek(offset)
            for line in f:
                if not line.endswith(b"\n"):
                    break                       # dòng đang ghi dở, để lần sau
                offset += len(line)
                if cwd is not None and b'"usage"' not in line:
                    continue
                try:
                    d = json.loads(line)
                except ValueError:
                    continue
                if not isinstance(d, dict):
                    continue
                cwd = cwd or d.get("cwd")
                m = d.get("message")
                u = m.get("usage") if isinstance(m, dict) else None
                if d.get("type") != "assistant" or not isinstance(u, dict) or m.get("model") == "<synthetic>":
                    continue
                try:
                    ts = datetime.fromisoformat(d["timestamp"].replace("Z", "+00:00")).timestamp()
                except (KeyError, ValueError, AttributeError):
                    continue
                n = lambda k: int(u.get(k) or 0)
                key = "%s|%s" % (m.get("id") or d.get("uuid"), d.get("requestId") or "")
                new = [int(ts), m.get("model") or "?", n("input_tokens"), n("output_tokens"),
                       n("cache_creation_input_tokens"), n("cache_read_input_tokens")]
                old = rec.get(key)
                if old:
                    new = [old[0], new[1]] + [max(a, b) for a, b in zip(old[2:], new[2:])]
                rec[key] = new
    return {"offset": offset, "cwd": cwd, "rec": rec}


def collect(now):
    old, cache, cutoff = load(CACHE, {}), {}, now - (KEEP_DAYS + 1) * 86400
    for p in sorted((CLAUDE / "projects").rglob("*.jsonl")):
        try:
            if p.stat().st_mtime >= cutoff:
                cache[str(p)] = parse_new(p, old.get(str(p), {}))
        except OSError:
            continue
    if cache != old:
        save(CACHE, cache)
    return cache


def model_name(m):
    parts = m.replace("claude-", "").split("-")
    if parts[-1].isdigit() and len(parts[-1]) == 8:
        parts.pop()
    words = [p for p in parts if not p.isdigit()]
    nums = [p for p in parts if p.isdigit()]
    return " ".join([w.capitalize() for w in words] + ([".".join(nums)] if nums else []))


def scan(force=False):
    now = time.time()
    poll_limits(now, force)
    today = datetime.fromtimestamp(now).date()
    days = [today - timedelta(days=i) for i in range(KEEP_DAYS - 1, -1, -1)]
    zero = lambda: [0, 0]                       # [token, cache đọc lại]
    per_day = defaultdict(zero)
    spans = {"today": 1, "week": 7, "month": KEEP_DAYS}
    agg = {s: {"total": zero(), "projects": defaultdict(zero), "models": defaultdict(zero)} for s in spans}
    seen = set()
    for path, f in collect(now).items():
        project = f["cwd"] or Path(path).parent.name
        for key, (ts, model, i, o, cw, cr) in f["rec"].items():
            if key in seen:                     # session resume chép lại lịch sử
                continue
            seen.add(key)
            day = datetime.fromtimestamp(ts).date()
            age = (today - day).days
            if not 0 <= age < KEEP_DAYS:
                continue
            buckets = [per_day[day]]
            for s, n in spans.items():
                if age < n:
                    buckets += [agg[s]["total"], agg[s]["projects"][project], agg[s]["models"][model_name(model)]]
            for b in buckets:
                b[0] += i + o + cw
                b[1] += cr

    names = {p for a in agg.values() for p in a["projects"]}
    base = defaultdict(set)
    for p in names:
        base[os.path.basename(p.rstrip("/")) or p].add(p)
    def short(p):
        b = os.path.basename(p.rstrip("/")) or p
        return b if len(base[b]) == 1 else "/".join(p.rstrip("/").split("/")[-2:])
    def rows(d, label=lambda x: x, top=8):
        r = sorted(d.items(), key=lambda kv: -kv[1][0])
        out = [{"id": k, "name": label(k), "tokens": v[0]} for k, v in r[:top]]
        if len(r) > top:
            out.append({"id": "…", "name": tr("rest", n=len(r) - top), "tokens": sum(v[0] for _, v in r[top:])})
        return out

    st = load(LIMITS, {})
    wins = st.get("windows", {})
    def limit(name):
        w = wins.get(name)
        return w and {"pct": float(w["pct"]), "resets_at": w["resets_at"],
                      "expired": w["resets_at"] is not None and w["resets_at"] <= now}
    print(json.dumps({
        "five_hour": limit("five_hour"), "seven_day": limit("seven_day"),
        "waiting": now - st.get("want", 0) < RETRY_FOR,
        "has_tokens": sum(agg["month"]["total"]) > 0,
        "note": tr(st["note"]) if st.get("note") in NOTES else st.get("note"),
        "updated_at": max([float(w["at"]) for w in wins.values()], default=None),
        "days": [{"id": str(d), "label": d.strftime(tr("day")), "tokens": per_day[d][0], "cache_read": per_day[d][1]}
                 for d in days[-14:]],
        "ranges": {s: {"tokens": a["total"][0], "cache_read": a["total"][1],
                       "projects": rows(a["projects"], short), "models": rows(a["models"])} for s, a in agg.items()},
    }, ensure_ascii=False))


# ---------- cài / gỡ hook ----------

def edit_settings(fn):
    path = Path(os.path.realpath(CLAUDE / "settings.json"))
    cfg = {}
    if path.exists() and path.read_text("utf-8").strip():
        try:
            cfg = json.loads(path.read_text("utf-8"))
        except ValueError as e:
            sys.exit(tr("bad_json", err=e))
    if not fn(cfg):
        return False
    if path.exists():
        DATA.mkdir(parents=True, exist_ok=True)
        (DATA / ("settings.backup-%s.json" % time.strftime("%Y%m%d-%H%M%S"))).write_bytes(path.read_bytes())
    mode = path.stat().st_mode if path.exists() else 0o600
    save(path, cfg, indent=2)
    os.chmod(path, mode)
    return True


def setup():
    """Người dùng không cần xài Claude Code, app chỉ mượn nó để hỏi hạn mức."""
    DATA.mkdir(parents=True, exist_ok=True)
    exes = find_claude()
    if not exes:
        print(tr("need_cli"))
        print(tr("paid"))                       # báo trước khi tải gì về máy
        try:
            answer = input(tr("ask_install")).strip().lower()
        except EOFError:
            answer = "n"
        if answer[:1] in ("n", "k"):
            sys.exit(1)
        subprocess.run(["/bin/bash", "-c", "curl -fsSL https://claude.ai/install.sh | bash"])
        exes = find_claude()
        if not exes:
            sys.exit(tr("no_cli"))
        told = True
    else:
        told = False
    exe = exes[0]
    print(tr("checking"), flush=True)
    if signed_out(exe):
        if not told:
            print(tr("paid"))
        print(tr("login_now"), flush=True)
        subprocess.run([exe, "auth", "login"], env=run_env(exe))
        if signed_out(exe):
            sys.exit(tr("login") + "\n" + tr("paid"))
    if ask_claude(exe, time.time())[1] == "no_data":
        sys.exit(tr("no_plan", exe=exe))        # không có số để hiện thì đừng cài


def check():
    poll_limits(time.time(), True)
    st = load(LIMITS, {})
    note = st.get("note")
    at = max([w["at"] for w in st.get("windows", {}).values()], default=0)
    print(tr(note) if note in NOTES else
          tr("check", s=summary(st), at=datetime.fromtimestamp(at).strftime("%H:%M")))


def install():
    def fn(cfg):
        cur = cfg.get("statusLine") or {}
        if HOOK_MARK in cur.get("command", ""):
            return False
        if not any((CLAUDE / "projects").rglob("*.jsonl")):
            return False                        # không xài Claude Code thì không đụng settings của nó
        if cur:
            save(PREV, cur)
        elif PREV.exists():
            PREV.unlink()
        cfg["statusLine"] = dict(cur, type="command", command=HOOK_CMD)
        return True
    if edit_settings(fn):
        print(tr("hooked"))


def uninstall():
    def fn(cfg):
        if HOOK_MARK not in (cfg.get("statusLine") or {}).get("command", ""):
            return False
        prev = load(PREV, None)
        if prev:
            cfg["statusLine"] = prev
        else:
            del cfg["statusLine"]
        return True
    if edit_settings(fn):
        print(tr("unhooked"))


if __name__ == "__main__":
    cmds = {"hook": hook, "scan": scan, "refresh": lambda: scan(True), "setup": setup, "check": check, "install": install, "uninstall": uninstall}
    if len(sys.argv) != 2 or sys.argv[1] not in cmds:
        sys.exit(__doc__)
    cmds[sys.argv[1]]()
