# Go Kim Xang Co Lao khoi Windows / uninstall
#
#   irm https://raw.githubusercontent.com/porodoo/colao-fuel-bar/main/windows/uninstall.ps1 | iex
#
# Claude Code va du lieu cua no van con nguyen. / Claude Code and its data are left alone.

& {
    $ErrorActionPreference = 'Stop'
    $dir = Join-Path $env:LOCALAPPDATA 'KimXangCoLao'
    $exe = Join-Path $dir 'KimXangCoLao.exe'
    if (Test-Path $exe) { Start-Process $exe -ArgumentList '-quit' -Wait -ErrorAction SilentlyContinue }
    Get-Process KimXangCoLao -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep 1
    Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'KimXangCoLao' -ErrorAction SilentlyContinue
    Remove-Item (Join-Path ([Environment]::GetFolderPath('Programs')) 'Kim Xang Co Lao.lnk') -ErrorAction SilentlyContinue
    if (Test-Path $dir) { Remove-Item $dir -Recurse -Force }
    if ((Get-UICulture).Name -like 'vi*') { Write-Host 'Da go app.' } else { Write-Host 'App removed.' }
}
