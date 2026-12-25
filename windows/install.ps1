# Kim Xang Co Lao cho Windows: cai hoac cap nhat / install or update
#
#   irm https://raw.githubusercontent.com/porodoo/colao-fuel-bar/main/windows/install.ps1 | iex
#
# Khong can quyen Administrator. File nay viet khong dau, vi Windows PowerShell doc sai chu co dau
# khi chay file tu o dia. / Plain ASCII on purpose: Windows PowerShell misreads accents in local files.

& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'  # co thanh tien trinh thi Windows PowerShell tai rat cham
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $vi = (Get-UICulture).Name -like 'vi*'
    function Say($a, $b) { if ($vi) { Write-Host $a } else { Write-Host $b } }

    $dir = Join-Path $env:LOCALAPPDATA 'KimXangCoLao'
    $exe = Join-Path $dir 'KimXangCoLao.exe'
    $new = "$exe.new"
    $first = -not (Test-Path $exe)
    New-Item -ItemType Directory -Force $dir | Out-Null

    Say 'Dang tai app...' 'Downloading the app...'
    if ($env:KXCL_EXE) {
        Copy-Item $env:KXCL_EXE $new -Force  # GitHub Actions thu script nay bang file vua build
    } else {
        Invoke-WebRequest 'https://github.com/porodoo/colao-fuel-bar/releases/latest/download/KimXangCoLao.exe' -OutFile $new -UseBasicParsing
    }
    if (-not $first) { Start-Process $exe -ArgumentList '-quit' -Wait -ErrorAction SilentlyContinue }
    Get-Process KimXangCoLao -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep 1
    Move-Item $new $exe -Force

    # App doc han muc qua Claude Code. May chua co thi hoi de cai bang bo cai chinh thuc cua Anthropic.
    $claude = Get-Command claude -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($claude) { Set-Content (Join-Path $dir 'claude-path') $claude.Source -Encoding UTF8 }
    $has = (Start-Process $exe -ArgumentList '-has-claude' -Wait -PassThru).ExitCode -eq 0
    if (-not $has -and -not $env:KXCL_EXE) {
        Say 'May chua co Claude Code. App can no de doc han muc, ban khong can dung toi.' 'Claude Code is not on this PC. The app reads your limits through it. You do not have to use it.'
        $ask = if ($vi) { 'Cai luon tu claude.ai? (Y/n)' } else { 'Install it from claude.ai now? (Y/n)' }
        if ((Read-Host $ask) -notmatch '^\s*n') {
            powershell.exe -NoProfile -ExecutionPolicy Bypass -Command 'irm https://claude.ai/install.ps1 | iex'
        }
    }

    if ($first) {  # chi lan dau, de lan cap nhat sau khong bat lai neu ban da tat
        $run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
        if (-not (Test-Path $run)) { New-Item $run -Force | Out-Null }
        Set-ItemProperty $run -Name 'KimXangCoLao' -Value "`"$exe`" -tray"
    }
    try {
        $link = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path ([Environment]::GetFolderPath('Programs')) 'Kim Xang Co Lao.lnk'))
        $link.TargetPath = $exe
        $link.Save()
    } catch {
        Say 'Khong tao duoc shortcut trong Start Menu. App van chay binh thuong.' 'Could not add the Start Menu shortcut. The app still works.'
    }

    Start-Process $exe -WorkingDirectory $dir
    Say 'Xong. Icon nam canh dong ho. Khong thay thi bam mui ten ^ roi keo icon ra taskbar.' 'Done. The icon is next to the clock. If you do not see it, click the ^ arrow and drag it onto the taskbar.'
}
