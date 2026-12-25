# Kim Xăng Cờ Lao

**English** · [Tiếng Việt](README-vi.md)

A fuel gauge for your Claude limits, in the macOS menu bar.

<img src="screenshot-en.png" width="369" alt="Kim Xăng Cờ Lao panel with the 5-hour and weekly limits, a 14-day token chart, and totals by project and model"><br><sub>Sample data</sub>

*Kim xăng* is Vietnamese for the needle on a fuel gauge. *Cờ Lao* is how "Claude" sounds when read in Vietnamese.

> Unofficial. Not affiliated with or endorsed by Anthropic. Claude is a trademark of Anthropic.

## What it shows

- **5-hour and weekly limits**: percent used, reset time and a countdown. Orange from 80%, red from 95%.
- **Notifications** when you reach 80% and 95%.
- **Claude Code tokens**: a 14-day chart, plus totals by project and model for today, 7 days and 30 days.
- **English or Vietnamese**: use the VI / EN switch at the bottom of the panel.

The token section only appears if you use Claude Code. If you only chat on the web or in the app, you still get both limits.

## Install

You need:

- macOS 13 or later
- Xcode Command Line Tools (`xcode-select --install`)
- A paid Claude plan: Pro, Max, Ultra, Team or seat-based Enterprise

The Free plan doesn't work. The app reads your limits through Claude Code, and Free doesn't include it.

```bash
git clone https://github.com/porodoo/colao-fuel-bar.git
cd colao-fuel-bar
bash install.sh
```

The script builds the app on your Mac, puts it in `~/Applications` and sets it to open at login. If Claude Code isn't on your Mac, the script offers to install it from claude.ai. If you aren't signed in, it opens your browser so you can sign in once. You don't have to use Claude Code. If the account has no limits to read, such as a Free account, the script stops without installing the app.

| To | Run |
|---|---|
| Update | `git pull && bash install.sh` |
| Uninstall | `bash install.sh uninstall` |
| Stop it opening at login | System Settings → General → Login Items |

## About the numbers

- **Limits** cover everything you use Claude for, not only Claude Code. They refresh every 5 minutes, or when you click Refresh. Claude Code sometimes answers with numbers it saved earlier, for up to an hour, for example right after you use a limit reset. The app shows how old the numbers are. After you click Refresh it checks again every minute, for up to 15 minutes, until newer ones arrive.
- **Tokens** cover Claude Code on this Mac only: input, output and cache writes. Cache reads are listed separately. This is an estimate from local logs, which can undercount.

## Change the notifications

Edit `usage.py`, then run `bash install.sh` again.

| To | Edit |
|---|---|
| Change the thresholds | `ALERTS = [50, 80, 95]` |
| Turn them off | `ALERTS = []` |
| Change the sound | In `notify`, replace `Ping` with a name from `/System/Library/Sounds` |
| Change the wording | The `alert` lines in `TEXT` |

Each threshold fires once per window. The orange and red colors are set separately, in `main.swift` (`LimitView` and `renderTitle`).

**No notifications?** Run this:

```bash
osascript -e 'display notification "Test" with title "Kim Xăng Cờ Lao" sound name "Ping"'
```

If nothing appears, open System Settings → Notifications and allow **Script Editor**, which is the name macOS uses for these notifications. Check your Focus mode too.

## Change the timing

| To | File | Edit |
|---|---|---|
| Check limits more or less often | `usage.py` | `POLL_EVERY = 300` (seconds, 30 or more) |
| Read the token logs more or less often | `main.swift` | `timeInterval: 30` |

## Troubleshooting

| The app says | Do this |
|---|---|
| Not signed in to Claude | Run `bash install.sh` again and sign in |
| Claude Code isn't on this Mac | Run `bash install.sh` again and let it install Claude Code |
| Claude Code returned no limits | Check that you signed in with a paid plan, not a Free account or an API key |

The limits come from the text that `claude -p "/usage"` prints. If Claude Code changes that text, the limits will stop showing until the app is updated.

## What it touches on your Mac

- `~/Applications/Kim Xang Co Lao.app`: the app
- `~/.kim-xang-co-lao/`: cached numbers, language choice and settings backups
- `~/.claude/settings.json`: only if you use Claude Code, adds a `statusLine` entry so limits update while you work in a terminal. Your existing status line keeps working and is restored when you uninstall.
- `~/Library/LaunchAgents/io.github.porodoo.kim-xang-co-lao.plist`: opens the app at login

The app makes no network requests of its own and never reads your Claude login. It reads one entry in `~/.claude.json`: the numbers Claude Code last saved and when it saved them. Claude Code may contact Anthropic when the app asks it for your limits.

## License

[MIT](LICENSE)
