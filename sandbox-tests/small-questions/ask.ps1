# Asks Windows and Winget small questions and only reports the answers.
param([string]$Winget = '')
$ErrorActionPreference = 'Continue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$work = Join-Path $env:RUNNER_TEMP 'questions'; New-Item -ItemType Directory -Force $work | Out-Null

function Ask([string[]]$arguments) {
  $began = Get-Date
  $text = & winget @arguments 2>&1 | ForEach-Object { "$_" }
  $code = $LASTEXITCODE
  $lines = @($text | Where-Object { $_ -match '\S' -and $_ -notmatch '^\s*[-\\|/]\s*$' })
  Write-Host ("ANSWER winget {0} | exit {1:X8} | {2} lines | {3:n0} s" -f ($arguments -join ' '), $code, $lines.Count, ((Get-Date) - $began).TotalSeconds)
  $lines | Select-Object -First 4 | ForEach-Object { Write-Host "    $_" }
  return ,$lines
}

if ($Winget) {
  $base = "https://github.com/microsoft/winget-cli/releases/download/$Winget"
  Invoke-WebRequest "$base/Microsoft.DesktopAppInstaller_8wekyb3d8bbwe.msixbundle" -OutFile "$work/winget.msixbundle"
  Invoke-WebRequest "$base/DesktopAppInstaller_Dependencies.zip" -OutFile "$work/deps.zip"
  Expand-Archive "$work/deps.zip" "$work/deps" -Force
  $architecture = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'x64' }
  Get-ChildItem "$work/deps/$architecture" -Filter *.appx | ForEach-Object { try { Add-AppxPackage $_.FullName -ErrorAction Stop } catch { Write-Host "DEPENDENCY $($_.Exception.Message.Split("`n")[0])" } }
  try { Add-AppxPackage "$work/winget.msixbundle" -ForceApplicationShutdown -ForceUpdateFromAnyVersion -ErrorAction Stop } catch { Write-Host "WINGET $($_.Exception.Message)" }
}
$accept = '--accept-source-agreements', '--disable-interactivity'
Write-Host "WINGET VERSION $(winget --version)"
$null = Ask (@('list', '--source', 'msstore') + $accept)
$null = Ask (@('list', '--source', 'msstore') + $accept)
$null = Ask (@('list', '--source', 'winget') + $accept)
$all = Ask (@('list') + $accept)
Write-Host "ROWS THAT NAME THE STORE $(@($all | Where-Object { $_ -match '\smsstore\s*$' }).Count), THE COMMUNITY $(@($all | Where-Object { $_ -match '\swinget\s*$' }).Count)"
$null = Ask (@('list', '--id', '9ZZZZZZZZZZZ', '--source', 'msstore', '-e') + $accept)
$null = Ask (@('list', '--id', 'Example.NoSuchApp', '--source', 'winget', '-e') + $accept)
foreach ($source in 'msstore', 'winget') {
  $file = "$work/$source.json"
  $null = Ask (@('export', '--source', $source, '--include-versions', '-o', $file) + $accept)
  Write-Host "EXPORT $source writes a file: $(Test-Path $file), $((Get-Item $file -ErrorAction SilentlyContinue).Length) bytes"
}

# May the folder of a running program get another name?
$app = Join-Path $work 'App'; New-Item -ItemType Directory -Force "$app/bin" | Out-Null
Copy-Item "$env:SystemRoot/System32/ping.exe" "$app/bin/example.exe"
Set-Content "$app/notes.txt" 'example'
function Rename-It($what) {
  try { [IO.Directory]::Move($app, "$app.away"); [IO.Directory]::Move("$app.away", $app); Write-Host "RENAME $what works" }
  catch { Write-Host "RENAME $what is refused: $($_.Exception.InnerException.GetType().Name) $('{0:X8}' -f $_.Exception.InnerException.HResult)" }
}
Rename-It 'with nothing running'
$run = Start-Process "$app/bin/example.exe" -ArgumentList '-n 30 127.0.0.1' -PassThru -WindowStyle Hidden -WorkingDirectory $env:SystemRoot
Start-Sleep 2; Rename-It 'while a program of a subfolder runs'; $run.Kill(); $run.WaitForExit(); Start-Sleep 1
Rename-It 'after it ended'
$here = Start-Process "$env:SystemRoot/System32/ping.exe" -ArgumentList '-n 30 127.0.0.1' -PassThru -WindowStyle Hidden -WorkingDirectory $app
Start-Sleep 2; Rename-It 'while another program has it as its working folder'; $here.Kill(); $here.WaitForExit(); Start-Sleep 1
$open = [IO.File]::Open("$app/notes.txt", 'Open', 'ReadWrite', 'ReadWrite, Delete')
Rename-It 'while a file is open and shared'; $open.Close()
Rename-It 'at the end'
exit 0
