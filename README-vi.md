# Kim Xăng Cờ Lao

[English](README.md) · **Tiếng Việt**

Kim xăng cho Claude, nằm trên thanh menu của Mac hoặc cạnh đồng hồ của Windows: liếc qua là biết còn xài được nhiêu.

<img src="screenshot-vi.png" width="369" align="top" alt="Kim Xăng Cờ Lao trên Mac: hạn mức phiên 5 giờ và tuần, biểu đồ token 14 ngày, tổng theo project và model"> <img src="screenshot-windows-vi.png" width="340" align="top" alt="Kim Xăng Cờ Lao trên Windows, cùng nội dung như bản Mac"><br><sub>Bản Mac và bản Windows, số liệu minh hoạ</sub>

> App cá nhân, không phải sản phẩm của Anthropic và không được Anthropic bảo trợ. Claude là nhãn hiệu của Anthropic.

## App có gì

- **Hạn mức phiên 5 giờ và tuần**: % đã dùng, giờ reset và đếm ngược. Cam từ 80%, đỏ từ 95%.
- **Thông báo** khi chạm mốc 80% và 95%.
- **Ghim lên màn hình** (Windows): bảng thu thành ô nhỏ luôn nổi trên các cửa sổ khác, kéo đi đâu cũng được.
- **Token Claude Code**: biểu đồ 14 ngày, kèm tổng theo project và model cho hôm nay, 7 ngày và 30 ngày.
- **Tiếng Việt hoặc tiếng Anh**: bấm VI / EN ở cuối bảng.

Phần token chỉ hiện khi bạn có xài Claude Code. Chỉ chat trên web hay app thì vẫn xem được cả hai hạn mức.

## Cài đặt

Cần gói Claude trả phí: Pro, Max, Ultra, Team hoặc Enterprise tính theo seat. Gói Free chưa dùng được, vì app đọc hạn mức qua Claude Code mà gói Free không có Claude Code. Bạn chỉ cần cài sẵn và đăng nhập Claude Code một lần, không cần xài tới nó.

### Mac

Cần macOS 13 trở lên và Xcode Command Line Tools (`xcode-select --install`).

```bash
git clone https://github.com/porodoo/colao-fuel-bar.git
cd colao-fuel-bar
bash install.sh
```

Script sẽ build app ngay trên máy bạn, bỏ vào `~/Applications` và cho app tự mở khi đăng nhập máy. Máy chưa có Claude Code thì script hỏi để cài từ claude.ai. Chưa đăng nhập thì script mở trình duyệt cho bạn đăng nhập. Tài khoản không có hạn mức để đọc, như gói Free, thì script báo rồi dừng, không cài app.

| Muốn | Làm |
|---|---|
| Cập nhật | `git pull && bash install.sh` |
| Gỡ | `bash install.sh uninstall` |
| Tắt tự mở | System Settings → General → Login Items |

### Windows

Cần Windows 10 (bản 1809 trở lên) hoặc Windows 11. Mở PowerShell rồi dán:

```powershell
irm https://raw.githubusercontent.com/porodoo/colao-fuel-bar/main/windows/install.ps1 | iex
```

Script tải app về và cho app tự mở cùng Windows, không cần quyền Administrator. Máy chưa có Claude Code thì script hỏi để cài từ claude.ai. Chưa đăng nhập thì bấm **Đăng nhập Claude** trong bảng của app.

Icon nằm cạnh đồng hồ: bấm để mở bảng, bấm chuột phải để mở menu. Windows 11 hay giấu icon mới, bạn bấm mũi tên **^** rồi kéo icon ra taskbar. Số trên icon là % phiên 5 giờ. Khi hạn mức tuần từ 80% trở lên và cao hơn phiên 5 giờ thì icon hiện số của tuần.

**Ghim lên màn hình:** bấm hình cái ghim ở góc trên của bảng, hoặc bấm chuột phải vào icon rồi chọn **Ghim lên màn hình**. Bảng thu lại thành ô nhỏ có % phiên 5 giờ, % tuần và giờ reset, luôn nằm trên các cửa sổ khác. Kéo ô tới chỗ bạn muốn, app nhớ chỗ đó cho lần sau. Bấm vào ô để mở bảng đầy đủ, rê chuột vào để thấy nút bỏ ghim và nút tắt. Game chạy toàn màn hình có thể che mất ô này.

| Muốn | Làm |
|---|---|
| Cập nhật | Chạy lại lệnh trên |
| Gỡ | `irm https://raw.githubusercontent.com/porodoo/colao-fuel-bar/main/windows/uninstall.ps1 \| iex` |
| Tắt tự mở | Bấm chuột phải vào icon, bỏ chọn **Mở cùng Windows** |

GitHub Actions build file `.exe` từ source trong thư mục `windows`. File chưa có chữ ký số nên máy bật Smart App Control có thể chặn. Muốn tự build thì cài [Go](https://go.dev/dl/), vào thư mục `windows` rồi chạy:

```powershell
go build -ldflags "-H windowsgui" -o KimXangCoLao.exe .
```

Claude Code cài trong WSL thì app chưa đọc được.

## Đọc số

- **Hạn mức** tính mọi thứ bạn dùng với Claude, không riêng Claude Code. App lấy lại số mỗi 5 phút, hoặc khi bạn bấm Làm mới. Claude Code đôi khi trả lời bằng số nó lưu sẵn, có thể cũ tới 1 giờ, ví dụ ngay sau khi bạn dùng lượt Reset. App ghi rõ số đang cũ bao lâu. Sau khi bấm Làm mới, app tự hỏi lại mỗi phút, tối đa 15 phút, tới khi có số mới.
- **Token** chỉ tính Claude Code trên máy này: input, output và ghi cache. Token đọc lại từ cache ghi riêng. Đây là số ước lượng theo log trên máy, có thể thấp hơn thực tế.

App đọc hạn mức từ chữ mà lệnh `claude -p "/usage"` in ra. Nếu Claude Code đổi cách ghi, phần hạn mức sẽ không hiện cho tới khi app được cập nhật.

## Chỉnh thông báo

Mỗi mốc chỉ báo 1 lần trong một chu kỳ.

### Mac

Sửa trong `usage.py`, xong chạy lại `bash install.sh`.

| Muốn | Sửa |
|---|---|
| Đổi mốc % | `ALERTS = [50, 80, 95]` |
| Tắt hết | `ALERTS = []` |
| Đổi âm thanh | Trong hàm `notify`, thay `Ping` bằng tên khác trong `/System/Library/Sounds` |
| Đổi câu chữ | Các dòng `alert` trong `TEXT` |

Màu cam và đỏ chỉnh riêng trong `main.swift` (`LimitView` và `renderTitle`).

**Không thấy thông báo?** Chạy thử:

```bash
osascript -e 'display notification "Thử" with title "Kim Xăng Cờ Lao" sound name "Ping"'
```

Nếu không hiện, vào System Settings → Notifications rồi bật **Script Editor**, vì macOS ghi thông báo của app dưới tên đó. Kiểm tra cả chế độ Focus.

### Windows

Bấm **Win + R**, dán dòng này rồi Enter để mở file cài đặt:

```
notepad "%LOCALAPPDATA%\KimXangCoLao\config.json"
```

| Muốn | Sửa |
|---|---|
| Đổi mốc % | `"alerts": [50, 80, 95],` |
| Tắt hết | `"alerts": [],` |

Lưu file rồi bấm **Làm mới** trong bảng là xong, không cần mở lại app. Nhớ giữ dấu phẩy ở cuối dòng, ghi sai thì app dùng số mặc định. Muốn về như ban đầu thì xoá file, app tự tạo lại.

**Không thấy thông báo?** Sửa thành `"alerts": [1],` rồi lưu và bấm **Làm mới** để thử. Nếu không hiện, vào Settings → System → Notifications, bật **Kim Xăng Cờ Lao** và tắt **Do not disturb**. Thử xong nhớ sửa mốc lại như cũ.

## Chỉnh thời gian

### Mac

| Muốn | File | Sửa |
|---|---|---|
| Bao lâu lấy lại hạn mức | `usage.py` | `POLL_EVERY = 300` (giây, từ 30 trở lên) |
| Bao lâu đọc lại log token | `main.swift` | `timeInterval: 30` |

### Windows

Cũng trong file `config.json` ở trên, tính bằng giây:

| Muốn | Sửa |
|---|---|
| Bao lâu lấy lại hạn mức | `"limits_seconds": 300,` (từ 30 trở lên) |
| Bao lâu đọc lại log token | `"tokens_seconds": 30` (từ 5 trở lên) |

## Lỗi hay gặp

Trên Windows, bảng của app ghi rõ bị gì và có sẵn nút để xem cách cài Claude Code hoặc đăng nhập. Trên Mac:

| App báo | Cách xử lý |
|---|---|
| Chưa đăng nhập Claude | Chạy lại `bash install.sh` rồi đăng nhập |
| Máy chưa có Claude Code | Chạy lại `bash install.sh` và cho nó cài Claude Code |
| Claude Code không trả về hạn mức | Xem lại đã đăng nhập bằng gói trả phí chưa, tài khoản Free và API key không có số này |

## App đụng vào những gì trên máy

Mac:

- `~/Applications/Kim Xang Co Lao.app`: app
- `~/.kim-xang-co-lao/`: số liệu đã lưu, ngôn ngữ đã chọn, bản backup settings
- `~/.claude/settings.json`: chỉ khi bạn có xài Claude Code, thêm mục `statusLine` để hạn mức cập nhật ngay lúc bạn làm trong terminal. Status line cũ của bạn vẫn chạy, gỡ app thì trả lại như trước.
- `~/Library/LaunchAgents/io.github.porodoo.kim-xang-co-lao.plist`: tự mở khi đăng nhập máy

Windows:

- `%LOCALAPPDATA%\KimXangCoLao\`: app, file cài đặt, số liệu đã lưu, ngôn ngữ đã chọn, chỗ đặt ô ghim
- Mục `KimXangCoLao` trong `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`: tự mở cùng Windows
- Shortcut `Kim Xang Co Lao` trong Start Menu
- Không đụng tới settings của Claude Code

App không tự gọi mạng và không đọc thông tin đăng nhập Claude của bạn. App có đọc một mục trong file `.claude.json` ở thư mục người dùng: số hạn mức Claude Code lưu lần gần nhất và giờ lưu. Khi app hỏi hạn mức, Claude Code có thể gọi về Anthropic.

## Giấy phép

[MIT](LICENSE)
