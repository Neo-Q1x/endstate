# Sends a folder to the Recycle Bin with the flat call of the shell, and only reports what happened.
$ErrorActionPreference = 'Continue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
Add-Type -TypeDefinition @'
using System; using System.Runtime.InteropServices;
public static class Shell {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  public struct Op { public IntPtr hwnd; public uint func; public string from; public string to; public ushort flags; public bool aborted; public IntPtr maps; public string title; }
  [DllImport("shell32.dll", CharSet = CharSet.Unicode)] static extern int SHFileOperationW(ref Op op);
  public static string Bin(string path, ushort flags) {
    var op = new Op { func = 3, from = path + "\0", flags = flags };
    int code = SHFileOperationW(ref op);
    return string.Format("code {0:X}, aborted {1}", code, op.aborted);
  }
}
'@
$work = Join-Path $env:LOCALAPPDATA 'Programs/Example Apps'
$quiet = 0x40 -bor 0x10 -bor 0x4 -bor 0x400          # allow undo, no confirmation, silent, no error window
$warn = $quiet -bor 0x4000                            # and warn before a real deletion
function New-App([string]$name, [int]$files = 3) {
  $app = Join-Path $work $name; New-Item -ItemType Directory -Force "$app/bin/deep" | Out-Null
  Copy-Item "$env:SystemRoot/System32/ping.exe" "$app/bin/example.exe"
  1..$files | ForEach-Object { Set-Content "$app/bin/deep/file$_.txt" "example $_" }
  Set-Content -LiteralPath "$app/bin/example.exe" -Stream Zone.Identifier -Value "[ZoneTransfer]`r`nZoneId=3"
  return (Resolve-Path $app).Path
}
function In-Bin([string]$name) { @((New-Object -ComObject Shell.Application).Namespace(10).Items() | Where-Object { $_.Name -eq $name }) }
function Try-It([string]$what, [string]$name, [string]$app, [int]$flags) {
  $answer = [Shell]::Bin($app, $flags)
  Write-Host ("BIN {0}: {1}; still at the place {2}; in the bin {3}; files left {4}" -f $what, $answer, (Test-Path $app), (In-Bin $name).Count, @(Get-ChildItem $app -Recurse -File -ErrorAction SilentlyContinue).Count)
}
Write-Host "BIN interactive $([Environment]::UserInteractive)"
$a = New-App 'Plain'; Try-It 'a plain folder' 'Plain' $a $warn
$item = In-Bin 'Plain' | Select-Object -First 1
if ($item) {
  $inside = Get-ChildItem $item.Path -Recurse -File
  Write-Host "BIN inside: $($inside.Count) files, mark kept: $([bool](Get-Item -LiteralPath "$($item.Path)/bin/example.exe" -Stream Zone.Identifier -ErrorAction SilentlyContinue))"
  [IO.Directory]::Move($item.Path, $a); Write-Host "BIN moved back: $(@(Get-ChildItem $a -Recurse -File).Count) files"
}
$b = New-App 'Running'; $run = Start-Process "$b/bin/example.exe" -ArgumentList '-n 40 127.0.0.1' -PassThru -WindowStyle Hidden -WorkingDirectory $env:SystemRoot
Start-Sleep 2; Try-It 'while its program runs' 'Running' $b $warn; Write-Host "BIN the program still runs: $(-not $run.HasExited)"; if (-not $run.HasExited) { $run.Kill(); $run.WaitForExit() }
$c = New-App 'Open'; $open = [IO.File]::Open("$c/bin/deep/file2.txt", 'Open', 'ReadWrite', 'Read'); Try-It 'while a file is open' 'Open' $c $warn; $open.Close()
$d = New-App 'Many' 5000; $began = Get-Date; Try-It 'with 5000 files' 'Many' $d $warn; Write-Host ("BIN seconds {0:n1}" -f ((Get-Date) - $began).TotalSeconds)
$link = Join-Path ([Environment]::GetFolderPath('Programs')) 'Example App.lnk'
$s = (New-Object -ComObject WScript.Shell).CreateShortcut($link); $s.TargetPath = "$env:SystemRoot\System32\ping.exe"; $s.Save()
Try-It 'an entry of the start menu' 'Example App' $link $warn
# A computer whose bin is switched off: does the shell ask, refuse or delete?
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Policies\Explorer'; New-Item -Force $key | Out-Null
New-ItemProperty -Force $key NoRecycleFiles -Value 1 -PropertyType DWord | Out-Null
foreach ($case in @(@('NoBinWarn', $warn), @('NoBinQuiet', $quiet))) {
  $e = New-App $case[0]
  $code = "Add-Type -TypeDefinition @'`n$((Get-Content $PSCommandPath -Raw) -replace '(?s)^.*?@''\r?\n(.*?)\r?\n''@.*$','$1')`n'@`n[Shell]::Bin('$e', $($case[1]))"
  $file = Join-Path $env:RUNNER_TEMP "$($case[0]).ps1"; Set-Content $file $code
  $p = Start-Process powershell -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $file -PassThru -NoNewWindow
  $ended = $p.WaitForExit(40000); if (-not $ended) { $p.Kill() }
  Write-Host ("BIN switched off, {0}: ended by itself {1}; still at the place {2}; in the bin {3}" -f $case[0], $ended, (Test-Path $e), (In-Bin $case[0]).Count)
}
exit 0
