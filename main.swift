import AppKit
import SwiftUI

// MARK: - Ngôn ngữ

enum Paths {
    static let data = NSHomeDirectory() + "/.kim-xang-co-lao"
}

enum Lang {
    static let file = Paths.data + "/lang"
    static var current: String = Lang.load()

    static func load() -> String {
        if let saved = try? String(contentsOfFile: file, encoding: .utf8) {
            return saved.trimmingCharacters(in: .whitespacesAndNewlines) == "vi" ? "vi" : "en"
        }
        let system = Locale.preferredLanguages.first ?? "en"
        return system.hasPrefix("vi") ? "vi" : "en"
    }

    static func save(_ lang: String) {
        current = lang
        try? lang.write(toFile: file, atomically: true, encoding: .utf8)
    }
}

/// Mỗi câu viết 2 thứ tiếng cạnh nhau: t("tiếng Việt", "English")
func t(_ vi: String, _ en: String) -> String {
    return Lang.current == "vi" ? vi : en
}

// MARK: - Dữ liệu (JSON do usage.py scan trả về)

struct Limit: Decodable {
    let pct: Double
    let resets_at: Double?
    let expired: Bool
}

struct Row: Decodable, Identifiable {
    let id: String
    let name: String
    let tokens: Int
}

struct Day: Decodable, Identifiable {
    let id: String
    let label: String
    let tokens: Int
    let cache_read: Int
}

struct Period: Decodable {
    let tokens: Int
    let cache_read: Int
    let projects: [Row]
    let models: [Row]
}

struct Usage: Decodable {
    let five_hour: Limit?
    let seven_day: Limit?
    let updated_at: Double?
    let note: String?
    let has_tokens: Bool
    let waiting: Bool
    let days: [Day]
    let ranges: [String: Period]
}

final class Store: ObservableObject {
    @Published var usage: Usage?
    @Published var error: String?
    // Truyền giờ hiện tại vào view: không có nó SwiftUI thấy số liệu không đổi
    // nên bỏ qua việc vẽ lại, đếm ngược sẽ đứng yên.
    @Published var now = Date()
    @Published var lang: String = Lang.current {
        didSet {
            Lang.save(lang)
            refresh()
        }
    }
    var onUpdate: (() -> Void)?
    private var running = false
    private var queued: Bool?       // có yêu cầu mới trong lúc đang đọc thì chạy tiếp sau đó

    func refresh(force: Bool = false) {
        if running {
            queued = force || (queued ?? false)
            return
        }
        running = true
        DispatchQueue.global(qos: .utility).async {
            var result: Usage?
            var message: String?
            do {
                result = try Store.scan(force ? "refresh" : "scan")
            } catch {
                message = t("Không đọc được dữ liệu: ", "Couldn't read data: ") + error.localizedDescription
            }
            let newUsage = result
            let newError = message
            DispatchQueue.main.async {
                self.running = false
                if let newUsage = newUsage { self.usage = newUsage }
                self.error = newError
                self.onUpdate?()
                if let next = self.queued {
                    self.queued = nil
                    self.refresh(force: next)
                }
            }
        }
    }

    private static func scan(_ command: String) throws -> Usage {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/python3")
        process.arguments = [Paths.data + "/usage.py", command]
        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = FileHandle.nullDevice
        try process.run()
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        return try JSONDecoder().decode(Usage.self, from: data)
    }
}

// MARK: - Định dạng

func short(_ n: Int) -> String {
    let v = Double(n)
    if v >= 1_000_000_000 { return String(format: "%.1fB", v / 1_000_000_000) }
    if v >= 1_000_000 { return String(format: "%.1fM", v / 1_000_000) }
    if v >= 1_000 { return String(format: "%.0fK", v / 1_000) }
    return String(n)
}

func remaining(_ epoch: Double, _ now: Date) -> String {
    let minutes = max(0, Int(((epoch - now.timeIntervalSince1970) / 60).rounded(.up)))
    let d = minutes / 1440
    let h = (minutes % 1440) / 60
    let m = minutes % 60
    if d > 0 { return t("\(d) ngày \(h) giờ", "\(d)d \(h)h") }
    if h > 0 { return t("\(h) giờ \(m) phút", "\(h)h \(m)m") }
    return t("\(m) phút", "\(m)m")
}

func clock(_ epoch: Double, _ now: Date) -> String {
    let date = Date(timeIntervalSince1970: epoch)
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: t("vi_VN", "en_US"))
    let sameDay = Calendar.current.isDate(date, inSameDayAs: now)
    formatter.dateFormat = sameDay ? "HH:mm" : t("HH:mm EEEE dd/MM", "HH:mm EEE MMM d")
    return formatter.string(from: date)
}

func ago(_ epoch: Double, _ now: Date) -> String {
    let minutes = Int((now.timeIntervalSince1970 - epoch) / 60)
    if minutes < 1 { return t("vừa xong", "just now") }
    if minutes < 60 { return t("\(minutes) phút trước", "\(minutes)m ago") }
    if minutes < 1440 { return t("\(minutes / 60) giờ trước", "\(minutes / 60)h ago") }
    return t("\(minutes / 1440) ngày trước", "\(minutes / 1440)d ago")
}

// MARK: - Giao diện

struct Bar: View {
    let fraction: Double
    let color: Color

    var body: some View {
        GeometryReader { geo in
            ZStack(alignment: .leading) {
                Capsule().fill(Color.primary.opacity(0.1))
                Capsule().fill(color)
                    .frame(width: geo.size.width * CGFloat(min(max(fraction, 0), 1)))
            }
        }
        .frame(height: 6)
    }
}

struct LimitView: View {
    let title: String
    let limit: Limit?
    let now: Date

    private var expired: Bool {
        guard let l = limit else { return false }
        if let r = l.resets_at, r <= now.timeIntervalSince1970 { return true }
        return l.expired
    }

    private var color: Color {
        guard let l = limit, !expired else { return .accentColor }
        if l.pct >= 95 { return .red }
        if l.pct >= 80 { return .orange }
        return .accentColor
    }

    // gần chạm hạn mức thì số % cũng đổi màu như thanh bên dưới
    private var valueColor: Color {
        guard let l = limit, !expired, l.pct >= 80 else { return .primary }
        return color
    }

    private var note: String {
        guard let l = limit else { return t("Chưa lấy được số", "No data yet") }
        if expired { return t("Đã qua giờ reset, đang chờ số mới", "Past reset time, waiting for new data") }
        guard let r = l.resets_at else { return t("Chưa bắt đầu chu kỳ mới", "New window hasn't started") }
        return t("Reset lúc \(clock(r, now)), còn \(remaining(r, now))",
                 "Resets at \(clock(r, now)), \(remaining(r, now)) left")
    }

    private var value: String {
        guard let l = limit, !expired else { return "–" }
        return "\(Int(l.pct))%"
    }

    private var fraction: Double {
        guard let l = limit, !expired else { return 0 }
        return l.pct / 100
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(title).fontWeight(.medium)
                Spacer()
                Text(value).fontWeight(.semibold).monospacedDigit().foregroundColor(valueColor)
            }
            Bar(fraction: fraction, color: color)
            Text(note).font(.caption).foregroundColor(.secondary)
        }
    }
}

struct DaysView: View {
    let days: [Day]

    private func tip(_ day: Day) -> String {
        let used = short(day.tokens)
        let cached = short(day.cache_read)
        return t("\(day.label): \(used) token, đọc cache \(cached)", "\(day.label): \(used) tokens, \(cached) cache reads")
    }

    private func barHeight(_ tokens: Int, _ top: Int) -> CGFloat {
        if tokens == 0 { return 0 }
        return max(2, 56 * CGFloat(tokens) / CGFloat(top))
    }

    var body: some View {
        let top = max(days.map { $0.tokens }.max() ?? 0, 1)
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(t("Token Claude Code, 14 ngày", "Claude Code tokens, 14 days")).fontWeight(.medium)
                Spacer()
                Text(t("cao nhất ", "peak ") + short(top)).font(.caption).foregroundColor(.secondary)
            }
            HStack(alignment: .bottom, spacing: 4) {
                ForEach(days) { day in
                    ZStack(alignment: .bottom) {
                        Color.primary.opacity(0.04)
                        Color.accentColor
                            .frame(height: barHeight(day.tokens, top))
                    }
                    .frame(height: 56)
                    .cornerRadius(2)
                    .help(tip(day))
                }
            }
            HStack {
                Text(days.first?.label ?? "")
                Spacer()
                Text(t("hôm nay", "today"))
            }
            .font(.caption).foregroundColor(.secondary)
        }
    }
}

struct RowsView: View {
    let title: String
    let rows: [Row]
    let total: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(title).fontWeight(.medium)
            ForEach(rows) { row in
                HStack(spacing: 8) {
                    Text(row.name).lineLimit(1).truncationMode(.middle)
                        .frame(width: 130, alignment: .leading)
                        .help(row.id)
                    Bar(fraction: Double(row.tokens) / Double(max(total, 1)), color: .accentColor)
                    Text(short(row.tokens)).monospacedDigit()
                        .frame(width: 52, alignment: .trailing)
                }
                .font(.callout)
            }
        }
    }
}

struct ContentView: View {
    @ObservedObject var store: Store
    @State private var span = "today"

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            // .id: đổi ngôn ngữ thì vẽ lại hết, kể cả view có số liệu không đổi
            content.id(store.lang)
            Divider()
            HStack {
                Picker("", selection: $store.lang) {
                    Text("VI").tag("vi")
                    Text("EN").tag("en")
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(width: 80)
                Spacer()
                Button(t("Làm mới", "Refresh")) { store.refresh(force: true) }
                Button(t("Thoát", "Quit")) { NSApplication.shared.terminate(nil) }
            }
            .controlSize(.small)
        }
        .padding(16)
        .frame(width: 340)
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline) {
                Text("Kim Xăng Cờ Lao").font(.headline)
                Spacer()
                if let at = store.usage?.updated_at {
                    Text(t("Hạn mức: ", "Limits: ") + ago(at, store.now))
                        .font(.caption).foregroundColor(.secondary)
                }
            }
            if let u = store.usage {
                if u.waiting {
                    Text(t("Claude Code chưa có số mới hơn. App đang tự hỏi lại mỗi phút.",
                           "Claude Code has no newer numbers yet. Checking again every minute."))
                        .font(.caption).foregroundColor(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                // Gói Ultra không có hạn mức 5 giờ: có số tuần mà không có số này thì ẩn dòng này
                if u.five_hour != nil || u.seven_day == nil {
                    LimitView(title: t("Phiên 5 giờ", "5-hour session"), limit: u.five_hour, now: store.now)
                }
                LimitView(title: t("Tuần", "Week"), limit: u.seven_day, now: store.now)
                if let n = u.note {
                    Text(t("Lỗi lấy hạn mức: ", "Couldn't get limits: ") + n)
                        .font(.caption).foregroundColor(.orange)
                        .fixedSize(horizontal: false, vertical: true)
                }
                // Không xài Claude Code thì ẩn cả phần token
                if u.has_tokens {
                    Divider()
                    DaysView(days: u.days)
                    Divider()
                    Picker("", selection: $span) {
                        Text(t("Hôm nay", "Today")).tag("today")
                        Text(t("7 ngày", "7 days")).tag("week")
                        Text(t("30 ngày", "30 days")).tag("month")
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    if let s = u.ranges[span] {
                        if s.tokens == 0 {
                            Text(t("Chưa có token nào trong khoảng này.", "No tokens in this period."))
                                .foregroundColor(.secondary)
                        } else {
                            Text(t("\(short(s.tokens)) token, thêm \(short(s.cache_read)) đọc từ cache",
                                   "\(short(s.tokens)) tokens, plus \(short(s.cache_read)) read from cache"))
                                .font(.callout).foregroundColor(.secondary)
                            RowsView(title: "Project", rows: s.projects, total: s.tokens)
                            RowsView(title: "Model", rows: s.models, total: s.tokens)
                        }
                    }
                }
            } else if store.error == nil {
                Text(t("Đang lấy số…", "Loading…")).foregroundColor(.secondary)
            }
            if let e = store.error {
                Text(e).font(.caption).foregroundColor(.red)
            }
        }
    }
}

// MARK: - Menu bar

final class AppDelegate: NSObject, NSApplicationDelegate {
    let store = Store()
    let popover = NSPopover()
    var item: NSStatusItem?
    var timer: Timer?
    var clockTimer: Timer?

    func applicationDidFinishLaunching(_ notification: Notification) {
        let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        statusItem.button?.title = "Kim Xăng …"
        statusItem.button?.target = self
        statusItem.button?.action = #selector(toggle)
        item = statusItem

        let host = NSHostingController(rootView: ContentView(store: store))
        if #available(macOS 13.0, *) {
            host.sizingOptions = [.preferredContentSize]
        }
        popover.contentViewController = host
        popover.behavior = .transient

        store.onUpdate = { [weak self] in self?.renderTitle() }
        store.refresh()
        timer = Timer.scheduledTimer(timeInterval: 30, target: self, selector: #selector(tick),
                                     userInfo: nil, repeats: true)
        clockTimer = Timer.scheduledTimer(timeInterval: 5, target: self, selector: #selector(tickClock),
                                          userInfo: nil, repeats: true)
    }

    @objc func tick() {
        store.refresh()
    }

    @objc func tickClock() {
        if popover.isShown { store.now = Date() }
    }

    @objc func toggle() {
        guard let button = item?.button else { return }
        if popover.isShown {
            popover.performClose(nil)
            return
        }
        store.now = Date()
        store.refresh()
        NSApplication.shared.activate(ignoringOtherApps: true)
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
    }

    func renderTitle() {
        guard let button = item?.button else { return }
        let font = NSFont.monospacedDigitSystemFont(ofSize: NSFont.systemFontSize, weight: .regular)
        let title = NSMutableAttributedString()
        let five = store.usage?.five_hour
        let week = store.usage?.seven_day
        var parts: [(String, Limit?)] = []
        if five != nil || week == nil { parts.append(("5h ", five)) }
        parts.append((parts.isEmpty ? "7d " : "  7d ", week))
        for (label, limit) in parts {
            title.append(NSAttributedString(string: label, attributes: [.font: font]))
            var text = "–"
            var attributes: [NSAttributedString.Key: Any] = [.font: font]
            if let l = limit, !l.expired {
                text = "\(Int(l.pct))%"
                if l.pct >= 95 {
                    attributes[.foregroundColor] = NSColor.systemRed
                } else if l.pct >= 80 {
                    attributes[.foregroundColor] = NSColor.systemOrange
                }
            }
            title.append(NSAttributedString(string: text, attributes: attributes))
        }
        button.attributedTitle = title
    }
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
