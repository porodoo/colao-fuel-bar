# Kim Xăng Cờ Lao

[English](README.md) · **Tiếng Việt**

Kim xăng cho Claude, nằm trên thanh menu của Mac: liếc lên là biết còn xài được nhiêu.

<img src="screenshot-vi.png" width="369" alt="Bảng Kim Xăng Cờ Lao: hạn mức phiên 5 giờ và tuần, biểu đồ token 14 ngày, tổng theo project và model"><br><sub>Số liệu minh hoạ</sub>

> App cá nhân, không phải sản phẩm của Anthropic và không được Anthropic bảo trợ. Claude là nhãn hiệu của Anthropic.

## App có gì

- **Hạn mức phiên 5 giờ và tuần**: % đã dùng, giờ reset và đếm ngược. Cam từ 80%, đỏ từ 95%.
- **Thông báo** khi chạm mốc 80% và 95%.
- **Token Claude Code**: biểu đồ 14 ngày, kèm tổng theo project và model cho hôm nay, 7 ngày và 30 ngày.
- **Tiếng Việt hoặc tiếng Anh**: bấm VI / EN ở cuối bảng.

Phần token chỉ hiện khi bạn có xài Claude Code. Chỉ chat trên web hay app thì vẫn xem được cả hai hạn mức.

## Cài đặt

Cần có:

- macOS 13 trở lên
- Xcode Command Line Tools (`xcode-select --install`)
- Gói Claude trả phí: Pro, Max, Ultra, Team hoặc Enterprise tính theo seat

Gói Free chưa dùng được. App đọc hạn mức qua Claude Code, mà gói Free không có Claude Code.

```bash
git clone https://github.com/porodoo/colao-fuel-bar.git
cd colao-fuel-bar
bash install.sh
```

Script sẽ build app ngay trên máy bạn, bỏ vào `~/Applications` và cho app tự mở khi đăng nhập máy. Máy chưa có Claude Code thì script hỏi để cài từ claude.ai. Chưa đăng nhập thì script mở trình duyệt cho bạn đăng nhập một lần. Bạn không cần xài tới Claude Code. Tài khoản không có hạn mức để đọc, như gói Free, thì script báo rồi dừng, không cài app.

| Muốn | Làm |
|---|---|
| Cập nhật | `git pull && bash install.sh` |
| Gỡ | `bash install.sh uninstall` |
| Tắt tự mở | System Settings → General → Login Items |

## Đọc số

- **Hạn mức** tính mọi thứ bạn dùng với Claude, không riêng Claude Code. App lấy lại số mỗi 5 phút, hoặc khi bạn bấm Làm mới. Claude Code đôi khi trả lời bằng số nó lưu sẵn, có thể cũ tới 1 giờ, ví dụ ngay sau khi bạn dùng lượt Reset. App ghi rõ số đang cũ bao lâu. Sau khi bấm Làm mới, app tự hỏi lại mỗi phút, tối đa 15 phút, tới khi có số mới.
- **Token** chỉ tính Claude Code trên máy này: input, output và ghi cache. Token đọc lại từ cache ghi riêng. Đây là số ước lượng theo log trên máy, có thể thấp hơn thực tế.

## Chỉnh thông báo

Sửa trong `usage.py`, xong chạy lại `bash install.sh`.

| Muốn | Sửa |
|---|---|
| Đổi mốc % | `ALERTS = [50, 80, 95]` |
| Tắt hết | `ALERTS = []` |
| Đổi âm thanh | Trong hàm `notify`, thay `Ping` bằng tên khác trong `/System/Library/Sounds` |
| Đổi câu chữ | Các dòng `alert` trong `TEXT` |

Mỗi mốc chỉ báo 1 lần trong một chu kỳ. Màu cam và đỏ chỉnh riêng trong `main.swift` (`LimitView` và `renderTitle`).

**Không thấy thông báo?** Chạy thử:

```bash
osascript -e 'display notification "Thử" with title "Kim Xăng Cờ Lao" sound name "Ping"'
```

Nếu không hiện, vào System Settings → Notifications rồi bật **Script Editor**, vì macOS ghi thông báo của app dưới tên đó. Kiểm tra cả chế độ Focus.

## Chỉnh thời gian

| Muốn | File | Sửa |
|---|---|---|
| Bao lâu lấy lại hạn mức | `usage.py` | `POLL_EVERY = 300` (giây, từ 30 trở lên) |
| Bao lâu đọc lại log token | `main.swift` | `timeInterval: 30` |

## Lỗi hay gặp

| App báo | Cách xử lý |
|---|---|
| Chưa đăng nhập Claude | Chạy lại `bash install.sh` rồi đăng nhập |
| Máy chưa có Claude Code | Chạy lại `bash install.sh` và cho nó cài Claude Code |
| Claude Code không trả về hạn mức | Xem lại đã đăng nhập bằng gói trả phí chưa, tài khoản Free và API key không có số này |

App đọc hạn mức từ chữ mà lệnh `claude -p "/usage"` in ra. Nếu Claude Code đổi cách ghi, phần hạn mức sẽ không hiện cho tới khi app được cập nhật.

## App đụng vào những gì trên máy

- `~/Applications/Kim Xang Co Lao.app`: app
- `~/.kim-xang-co-lao/`: số liệu đã lưu, ngôn ngữ đã chọn, bản backup settings
- `~/.claude/settings.json`: chỉ khi bạn có xài Claude Code, thêm mục `statusLine` để hạn mức cập nhật ngay lúc bạn làm trong terminal. Status line cũ của bạn vẫn chạy, gỡ app thì trả lại như trước.
- `~/Library/LaunchAgents/io.github.porodoo.kim-xang-co-lao.plist`: tự mở khi đăng nhập máy

App không tự gọi mạng và không đọc thông tin đăng nhập Claude của bạn. App có đọc một mục trong `~/.claude.json`: số hạn mức Claude Code lưu lần gần nhất và giờ lưu. Khi app hỏi hạn mức, Claude Code có thể gọi về Anthropic.

## Giấy phép

[MIT](LICENSE)
