# Restores into places that are hard on a real Windows, takes it back, and saves a file that is only online.
# It only reports. Each line begins with CASE.
param([Parameter(Mandatory)][string]$Engine, [Parameter(Mandatory)][string]$Repo)
$ErrorActionPreference = 'Continue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
if ($env:RUNNER_ENVIRONMENT -ne 'github-hosted') { throw 'This runs only on a GitHub runner.' }
$env:ENDSTATE_ROOT = $Repo
$work = Join-Path $env:RUNNER_TEMP 'hard'; New-Item -ItemType Directory -Force $work | Out-Null
$Engine = (Resolve-Path $Engine).Path

function Engine([string[]]$arguments) {
  $out = Join-Path $work 'out.txt'; $err = Join-Path $work 'err.txt'
  $p = Start-Process $Engine -ArgumentList $arguments -NoNewWindow -PassThru -RedirectStandardOutput $out -RedirectStandardError $err
  $null = $p.Handle
  if (-not $p.WaitForExit(180000)) { $p.Kill(); return @{ code = 'no end in 3 minutes'; text = '' } }
  return @{ code = $p.ExitCode; text = ([IO.File]::ReadAllText($out) + [IO.File]::ReadAllText($err)) }
}
function Reason([string]$text) { ([regex]::Matches($text, '"(?:code|reason|status|message)":\s*"([^"]{1,140})"') | ForEach-Object { $_.Groups[1].Value } | Select-Object -Unique -First 8) -join '; ' }

# One case: a target with old bytes, a setup with new ones, then restore and revert.
function Test-Case([string]$name, [string]$type, [string]$target, [byte[]]$old, [byte[]]$new, [scriptblock]$before, [scriptblock]$after, [string]$real = $target) {
  $setup = Join-Path $work ($name -replace '\W', '-'); New-Item -ItemType Directory -Force "$setup/configs/example" | Out-Null
  [IO.File]::WriteAllBytes("$setup/configs/example/file", $new)
  if ($old) { New-Item -ItemType Directory -Force (Split-Path $real) | Out-Null; [IO.File]::WriteAllBytes($real, $old) }
  $entry = @{ type = $type; source = './configs/example/file'; target = $target; backup = $true }
  $json = @{ version = 1; name = 'example'; apps = @(); verify = @(); restore = @($entry) } | ConvertTo-Json -Depth 6
  [IO.File]::WriteAllText("$setup/manifest.jsonc", $json)
  $held = if ($before) { & $before $real }
  $done = Engine @('restore', '--manifest', "`"$setup/manifest.jsonc`"", '--enable-restore', '--json')
  if ($held -is [IDisposable]) { $held.Dispose() }
  $now = if (Test-Path -LiteralPath $real) { [IO.File]::ReadAllBytes($real) } else { @() }
  $same = { param($a, $b) (@($a) -join ',') -eq (@($b) -join ',') }
  $state = if (& $same $now $new) { 'new' } elseif (& $same $now $old) { 'old' } else { "other ($($now.Count) bytes: $([Text.Encoding]::Unicode.GetString([byte[]]$now) -replace '\s+', ' '))" }
  $back = Engine @('revert', '--json')
  $now = if (Test-Path -LiteralPath $real) { [IO.File]::ReadAllBytes($real) } else { @() }
  $undone = if (& $same $now $old) { 'as before' } else { "$($now.Count) bytes, not as before" }
  Write-Host ("CASE {0} | restore exit {1}, file is {2} | revert exit {3}, file is {4} | {5}" -f $name, $done.code, $state, $back.code, $undone, (Reason $done.text))
  if ($after) { & $after $real }
}
$old = [Text.Encoding]::UTF8.GetBytes("old`r`n"); $new = [Text.Encoding]::UTF8.GetBytes("new and longer`r`n")
$root = Join-Path $env:LOCALAPPDATA 'Example Places'; New-Item -ItemType Directory -Force $root | Out-Null

Test-Case 'plain file' 'copy' "$root\plain\file.txt" $old $new
Test-Case 'open and not shared' 'copy' "$root\held\file.txt" $old $new { param($f) [IO.File]::Open($f, 'Open', 'ReadWrite', 'None') }
Test-Case 'open and shared for reading' 'copy' "$root\read\file.txt" $old $new { param($f) [IO.File]::Open($f, 'Open', 'Read', 'Read') }
Test-Case 'open and shared for everything' 'copy' "$root\all\file.txt" $old $new { param($f) [IO.File]::Open($f, 'Open', 'ReadWrite', 'ReadWrite, Delete') }
Test-Case 'read-only file' 'copy' "$root\readonly\file.txt" $old $new { param($f) (Get-Item -LiteralPath $f).IsReadOnly = $true } { param($f) Write-Host "CASE   read-only afterwards: $((Get-Item -LiteralPath $f).IsReadOnly)" }
$u = [Text.Encoding]::Unicode; $mark = [byte[]](0xFF, 0xFE)
Test-Case 'UTF-16 ini' 'merge-ini' "$root\ini\file.ini" ($mark + $u.GetBytes("[One]`r`na=1`r`nb=2`r`n[Other]`r`nkeep=yes`r`n")) ($mark + $u.GetBytes("[One]`r`na=9`r`n"))
Test-Case 'accents and spaces' 'copy' "$root\Größe – õäöü 設定\my file.txt" $old $new
$fso = New-Object -ComObject Scripting.FileSystemObject
New-Item -ItemType Directory -Force "$root\A long folder name\deep" | Out-Null
$short = $fso.GetFolder("$root\A long folder name").ShortPath
Test-Case "short name ($(if ($short -match '~') { 'yes' } else { 'none on this drive' }))" 'copy' "$short\deep\file.txt" $old $new $null $null "$root\A long folder name\deep\file.txt"
New-Item -ItemType Directory -Force "$root\real" | Out-Null; New-Item -ItemType Junction -Path "$root\junction" -Target "$root\real" | Out-Null
Test-Case 'behind a junction' 'copy' "$root\junction\file.txt" $old $new
subst X: "$root\real"; Test-Case 'a drive made with subst' 'copy' 'X:\sub\file.txt' $old $new; subst X: /D
$long = "$root\" + ((1..6 | ForEach-Object { 'a folder with a rather long name number ' + $_ }) -join '\')
Test-Case "long path ($($long.Length + 9))" 'copy' "$long\file.txt" $null $new $null $null "\\?\$long\file.txt"
[IO.File]::WriteAllBytes("$root\first.txt", $old); New-Item -ItemType HardLink -Path "$root\second.txt" -Target "$root\first.txt" | Out-Null
Test-Case 'one file with two names' 'copy' "$root\second.txt" $null $new $null { Write-Host "CASE   the other name holds: $([IO.File]::ReadAllText("$root\first.txt").Trim())" }

# A file that is only online, as a cloud service leaves it while its program does not run.
Add-Type -TypeDefinition @'
using System; using System.Runtime.InteropServices;
public static class Cloud {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)] struct Registration { public uint Size; [MarshalAs(UnmanagedType.LPWStr)] public string Name; [MarshalAs(UnmanagedType.LPWStr)] public string Version; public IntPtr RootId; public uint RootIdLength; public IntPtr FileId; public uint FileIdLength; public Guid Provider; }
  [StructLayout(LayoutKind.Sequential)] struct Policies { public uint Size; public ushort Hydration; public ushort HydrationModifier; public ushort Population; public ushort PopulationModifier; public uint InSync; public uint HardLink; public uint Placeholder; }
  [StructLayout(LayoutKind.Sequential)] struct Basic { public long Created, Accessed, Written, Changed; public uint Attributes; }
  [StructLayout(LayoutKind.Sequential)] struct Meta { public Basic Basic; public long Size; }
  [StructLayout(LayoutKind.Sequential)] struct Info { public IntPtr Name; public Meta Meta; public IntPtr Id; public uint IdLength; public uint Flags; public int Result; public long Usn; }
  [DllImport("cldapi.dll", CharSet = CharSet.Unicode)] static extern int CfRegisterSyncRoot(string path, ref Registration r, ref Policies p, uint flags);
  [DllImport("cldapi.dll", CharSet = CharSet.Unicode)] static extern int CfCreatePlaceholders(string path, [In, Out] Info[] infos, uint count, uint flags, out uint done);
  [DllImport("cldapi.dll", CharSet = CharSet.Unicode)] public static extern int CfUnregisterSyncRoot(string path);
  public static string Make(string folder, string name, long size) {
    IntPtr id = Marshal.StringToHGlobalUni("example"); long now = DateTime.UtcNow.ToFileTimeUtc();
    var r = new Registration { Name = "Example Cloud", Version = "1.0", RootId = id, RootIdLength = 14, Provider = Guid.NewGuid() }; r.Size = (uint)Marshal.SizeOf(typeof(Registration));
    var p = new Policies { Hydration = 2, Population = 3 }; p.Size = (uint)Marshal.SizeOf(typeof(Policies));
    int first = CfRegisterSyncRoot(folder, ref r, ref p, 0);
    var i = new Info[1]; i[0].Name = Marshal.StringToHGlobalUni(name); i[0].Id = id; i[0].IdLength = 14; i[0].Flags = 2; i[0].Meta.Size = size;
    i[0].Meta.Basic = new Basic { Created = now, Accessed = now, Written = now, Changed = now, Attributes = 0x80 };
    uint done; int second = CfCreatePlaceholders(folder, i, 1, 0, out done);
    return string.Format("register {0:X8}, create {1:X8}, made {2}, result {3:X8}", first, second, done, i[0].Result);
  }
}
'@
$cloud = Join-Path $env:APPDATA 'Example Notes'; New-Item -ItemType Directory -Force "$cloud\more" | Out-Null
Set-Content "$cloud\here.txt" 'here'; Set-Content "$cloud\more\also.txt" 'also here'
Write-Host "CASE online file: $([Cloud]::Make($cloud, 'online.txt', 1234)), attributes $('{0:X}' -f [int](Get-Item -LiteralPath "$cloud\online.txt" -ErrorAction SilentlyContinue).Attributes)"
$began = Get-Date; try { [IO.File]::ReadAllText("$cloud\online.txt") | Out-Null; $read = 'can be read' } catch { $read = "$($_.Exception.InnerException.HResult.ToString('X8')) $($_.Exception.InnerException.Message)" }
Write-Host ("CASE reading it by hand: {0} after {1:n0} s" -f $read, ((Get-Date) - $began).TotalSeconds)
$save = Join-Path $work 'save.zip'; $began = Get-Date
$done = Engine @('capture', '--out', "`"$save`"", '--json')
Write-Host ("CASE a save with it: exit {0} after {1:n0} s, file written {2}" -f $done.code, ((Get-Date) - $began).TotalSeconds, (Test-Path $save))
if (Test-Path $save) {
  Add-Type -AssemblyName System.IO.Compression.FileSystem
  $zip = [IO.Compression.ZipFile]::OpenRead($save); $zip.Entries | Where-Object { $_.FullName -match 'example-notes' } | ForEach-Object { Write-Host "CASE   in the save: $($_.FullName), $($_.Length) bytes" }; $zip.Dispose()
}
[regex]::Matches($done.text, '[^{}]{0,300}online\.txt[^{}]{0,200}') | Select-Object -First 3 | ForEach-Object { Write-Host "CASE   told: $($_.Value -replace '\s+', ' ')" }
[regex]::Matches($done.text, '[^{}]{0,200}example-notes[^{}]{0,300}') | Select-Object -First 3 | ForEach-Object { Write-Host "CASE   module: $($_.Value -replace '\s+', ' ')" }
$null = [Cloud]::CfUnregisterSyncRoot($cloud)
exit 0
