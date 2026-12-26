# Kim Xăng Cờ Lao

**English** · [Tiếng Việt](README-vi.md)

A fuel gauge for your Claude limits, in the macOS menu bar or next to the Windows clock.

<img src="screenshot-en.png" width="369" align="top" alt="Kim Xăng Cờ Lao on a Mac: the 5-hour and weekly limits, a 14-day token chart, and totals by project and model"> <img src="screenshot-windows-en.png" width="340" align="top" alt="Kim Xăng Cờ Lao on Windows, showing the same information as on a Mac"><br><sub>On Mac and on Windows, with sample data</sub>

*Kim xăng* is Vietnamese for the needle on a fuel gauge. *Cờ Lao* is how "Claude" sounds when read in Vietnamese.

> Unofficial. Not affiliated with or endorsed by Anthropic. Claude is a trademark of Anthropic.

## What it shows

- **5-hour and weekly limits**: percent used, reset time and a countdown. Orange from 80%, red from 95%.
- **Notifications** when you reach 80% and 95%.
- **Pin to screen** (Windows): shrinks the panel to a small box that stays on top of your other windows. Drag it anywhere.
- **Claude Code tokens**: a 14-day chart, plus totals by project and model for today, 7 days and 30 days.
- **English or Vietnamese**: use the VI / EN switch at the bottom of the panel.

The token section only appears if you use Claude Code. If you only chat on the web or in the app, you still get both limits.

## Install

You need a paid Claude plan: Pro, Max, Ultra, Team or seat-based Enterprise. The Free plan doesn't work, because the app reads your limits through Claude Code and Free doesn't include it. Claude Code only has to be installed and signed in once. You don't have to use it.

### Mac

You need macOS 13 or later and Xcode Command Line Tools (`xcode-select --install`).

```bash
git clone https://github.com/porodoo/colao-fuel-bar.git
cd colao-fuel-bar
bash install.sh
```

The script builds the app on your Mac, puts it in `~/Applications` and sets it to open at login. If Claude Code isn't on your Mac, the script offers to install it from claude.ai. If you aren't signed in, it opens your browser so you can sign in. If the account has no limits to read, such as a Free account, the script stops without installing the app.

| To | Run |
|---|---|
| Update | `git pull && bash install.sh` |
| Uninstall | `bash install.sh uninstall` |
| Stop it opening at login | System Settings → General → Login Items |

### Windows

You need Windows 10 (version 1809 or later) or Windows 11. Open PowerShell and paste:

```powershell
irm https://raw.githubusercontent.com/porodoo/colao-fuel-bar/main/windows/install.ps1 | iex
```

The script downloads the app and sets it to start with Windows. It doesn't need Administrator rights. If Claude Code isn't on your PC, the script offers to install it from claude.ai. If you aren't signed in, click **Sign in to Claude** in the app's panel.

The icon sits next to the clock. Click it to open the panel, or right-click it for a menu. Windows 11 often hides new icons: click the **^** arrow and drag the icon onto the taskbar. The number on the icon is your 5-hour percentage. Once the weekly limit reaches 80% and is the higher of the two, the icon shows that instead.

**Pin it to your screen:** click the pin at the top of the panel, or right-click the icon and choose **Pin to screen**. The panel shrinks to a small box with both percentages and reset times, and it stays on top of your other windows. Drag it where you want it and the app remembers the spot. Click the box to open the full panel, or point at it to see the unpin and close buttons. A game running full screen may cover the box.

| To | Do this |
|---|---|
| Update | Run the command above again |
| Uninstall | `irm https://raw.githubusercontent.com/porodoo/colao-fuel-bar/main/windows/uninstall.ps1 \| iex` |
| Stop it starting with Windows | Right-click the icon and untick **Start with Windows** |

GitHub Actions builds the `.exe` from the source in the `windows` folder. It isn't code-signed, so a PC with Smart App Control turned on may block it. To build it yourself, install [Go](https://go.dev/dl/), open the `windows` folder and run:

```powershell
go build -ldflags "-H windowsgui" -o KimXangCoLao.exe .
```

The app can't read a Claude Code that is installed inside WSL.

## About the numbers

- **Limits** cover everything you use Claude for, not only Claude Code. They refresh every 5 minutes, or when you click Refresh. Claude Code sometimes answers with numbers it saved earlier, for up to an hour, for example right after you use a limit reset. The app shows how old the numbers are. After you click Refresh it checks again every minute, for up to 15 minutes, until newer ones arrive.
- **Tokens** cover Claude Code on this computer only: input, output and cache writes. Cache reads are listed separately. This is an estimate from local logs, which can undercount.

The limits come from the text that `claude -p "/usage"` prints. If Claude Code changes that text, the limits will stop showing until the app is updated.

## Change the notifications

Each threshold fires once per window.

### Mac

Edit `usage.py`, then run `bash install.sh` again.

| To | Edit |
|---|---|
| Change the thresholds | `ALERTS = [50, 80, 95]` |
| Turn them off | `ALERTS = []` |
| Change the sound | In `notify`, replace `Ping` with a name from `/System/Library/Sounds` |
| Change the wording | The `alert` lines in `TEXT` |

The orange and red colors are set separately, in `main.swift` (`LimitView` and `renderTitle`).

**No notifications?** Run this:

```bash
osascript -e 'display notification "Test" with title "Kim Xăng Cờ Lao" sound name "Ping"'
```

If nothing appears, open System Settings → Notifications and allow **Script Editor**, which is the name macOS uses for these notifications. Check your Focus mode too.

### Windows

Press **Win + R**, paste this and press Enter to open the settings file:

```
notepad "%LOCALAPPDATA%\KimXangCoLao\config.json"
```

| To | Edit |
|---|---|
| Change the thresholds | `"alerts": [50, 80, 95],` |
| Turn them off | `"alerts": [],` |

Save the file and click **Refresh** in the panel. You don't have to restart the app. Keep the comma at the end of the line: if the file has a mistake in it, the app uses the default numbers. To start over, delete the file and the app makes a new one.

**No notifications?** Change it to `"alerts": [1],` then save and click **Refresh** to test. If nothing appears, open Settings → System → Notifications, turn on **Kim Xăng Cờ Lao** and turn off **Do not disturb**. Put your thresholds back when you're done.

## Change the timing

### Mac

| To | File | Edit |
|---|---|---|
| Check limits more or less often | `usage.py` | `POLL_EVERY = 300` (seconds, 30 or more) |
| Read the token logs more or less often | `main.swift` | `timeInterval: 30` |

### Windows

In the same `config.json`, in seconds:

| To | Edit |
|---|---|
| Check limits more or less often | `"limits_seconds": 300,` (30 or more) |
| Read the token logs more or less often | `"tokens_seconds": 30` (5 or more) |

## Troubleshooting

On Windows, the panel says what's wrong and has a button to sign in or see how to install Claude Code. On Mac:

| The app says | Do this |
|---|---|
| Not signed in to Claude | Run `bash install.sh` again and sign in |
| Claude Code isn't on this Mac | Run `bash install.sh` again and let it install Claude Code |
| Claude Code returned no limits | Check that you signed in with a paid plan, not a Free account or an API key |

## What it touches on your computer

Mac:

- `~/Applications/Kim Xang Co Lao.app`: the app
- `~/.kim-xang-co-lao/`: cached numbers, language choice and settings backups
- `~/.claude/settings.json`: only if you use Claude Code, adds a `statusLine` entry so limits update while you work in a terminal. Your existing status line keeps working and is restored when you uninstall.
- `~/Library/LaunchAgents/io.github.porodoo.kim-xang-co-lao.plist`: opens the app at login

Windows:

- `%LOCALAPPDATA%\KimXangCoLao\`: the app, its settings file, cached numbers, language choice and where you pinned the box
- The `KimXangCoLao` value in `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`: starts the app with Windows
- The `Kim Xang Co Lao` shortcut in the Start Menu
- It doesn't change your Claude Code settings

The app makes no network requests of its own and never reads your Claude login. It reads one entry in `.claude.json` in your user folder: the numbers Claude Code last saved and when it saved them. Claude Code may contact Anthropic when the app asks it for your limits.

## License

[MIT](LICENSE)
