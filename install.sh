#!/bin/bash
# Cài / install:    bash install.sh
# Gỡ / uninstall:   bash install.sh uninstall
set -euo pipefail
cd "$(dirname "$0")"
ID="io.github.porodoo.kim-xang-co-lao"
DATA="$HOME/.kim-xang-co-lao"
APP="$HOME/Applications/Kim Xang Co Lao.app"
AGENT="$HOME/Library/LaunchAgents/$ID.plist"

# Ngôn ngữ: theo nút VI / EN trong app, chưa chọn thì theo ngôn ngữ của máy
UI=en
if [ -f "$DATA/lang" ]; then
  UI="$(cat "$DATA/lang")"
elif defaults read -g AppleLanguages 2>/dev/null | sed -n 2p | grep -Eq '^ *"?vi'; then
  UI=vi
fi
say() { if [ "$UI" = vi ]; then echo "$1"; else echo "$2"; fi; }

if [ "${1:-}" = "uninstall" ]; then
  launchctl bootout "gui/$(id -u)/$ID" 2>/dev/null || true
  pkill -x KimXangCoLao || true
  if [ -f "$DATA/usage.py" ]; then /usr/bin/python3 "$DATA/usage.py" uninstall; fi
  rm -f "$AGENT"
  rm -rf "$APP"
  say "Đã gỡ app. Dữ liệu và bản backup settings còn ở $DATA, xoá tay nếu không cần." \
      "App removed. Data and settings backups are still in $DATA. Delete that folder if you don't need it."
  exit 0
fi

if ! xcode-select -p >/dev/null 2>&1; then
  say "Thiếu Xcode Command Line Tools. Chạy: xcode-select --install, xong chạy lại file này." \
      "Xcode Command Line Tools are missing. Run: xcode-select --install, then run this again."
  exit 1
fi
if [ ! -d "$HOME/.claude" ]; then
  say "Không thấy ~/.claude. Cài và chạy Claude Code một lần trước đã." \
      "~/.claude not found. Install Claude Code and run it once first."
  exit 1
fi

say "Đang build…" "Building…"
BUILD="$(mktemp -d)"
trap 'rm -rf "$BUILD"' EXIT
xcrun swiftc -O -swift-version 5 -target "$(uname -m)-apple-macos12.0" main.swift -o "$BUILD/KimXangCoLao"

pkill -x KimXangCoLao || true
mkdir -p "$DATA" "$APP/Contents/MacOS" "$(dirname "$AGENT")"
[ -f "$DATA/lang" ] || echo "$UI" > "$DATA/lang"
command -v claude > "$DATA/claude-path" || true
cp usage.py "$DATA/usage.py"
cp "$BUILD/KimXangCoLao" "$APP/Contents/MacOS/KimXangCoLao"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Kim Xăng Cờ Lao</string>
  <key>CFBundleDisplayName</key><string>Kim Xăng Cờ Lao</string>
  <key>CFBundleIdentifier</key><string>$ID</string>
  <key>CFBundleExecutable</key><string>KimXangCoLao</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>LSUIElement</key><true/>
</dict></plist>
PLIST
codesign --force --sign - "$APP"
/usr/bin/python3 "$DATA/usage.py" install

# Tự mở khi đăng nhập máy (có hiệu lực từ lần đăng nhập sau)
cat > "$AGENT" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>$ID</string>
  <key>ProgramArguments</key><array><string>$APP/Contents/MacOS/KimXangCoLao</string></array>
  <key>AssociatedBundleIdentifiers</key><string>$ID</string>
  <key>ProcessType</key><string>Interactive</string>
  <key>RunAtLoad</key><true/>
</dict></plist>
PLIST

open "$APP"
say "Xong. Nhìn lên thanh menu, góc phải." "Done. Look at the right side of your menu bar."
