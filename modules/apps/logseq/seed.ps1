<#
.SYNOPSIS
    Seeds meaningful Logseq configuration for curation testing.

.DESCRIPTION
    Sets up Logseq configuration files with representative non-default values.
    Used by the curation workflow to generate representative config files
    for module validation.

    Configures:
    - config\config.edn (the options for every graph)
    - preferences.json (UI preferences)

    DOES NOT configure:
    - Graph data (pages, journals)
    - Plugin data
    - Sync tokens

.EXAMPLE
    .\seed.ps1
#>
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'

function Write-Step {
    param([string]$Message)
    Write-Host "[SEED] $Message" -ForegroundColor Yellow
}

function Write-Pass {
    param([string]$Message)
    Write-Host "[PASS] $Message" -ForegroundColor Green
}

Write-Host ""
Write-Host "=" * 60 -ForegroundColor Cyan
Write-Host " Logseq Configuration Seeding (Curation Mode)" -ForegroundColor Cyan
Write-Host "=" * 60 -ForegroundColor Cyan
Write-Host ""

# ============================================================================
# PATHS
# ============================================================================
$logseqDir = Join-Path $env:USERPROFILE ".logseq"

$configDir = Join-Path $logseqDir "config"

if (-not (Test-Path $configDir)) {
    Write-Step "Creating .logseq\config directory..."
    New-Item -ItemType Directory -Path $configDir -Force | Out-Null
}

# ============================================================================
# CONFIG.EDN
# ============================================================================
Write-Step "Writing config.edn..."

$configPath = Join-Path $configDir "config.edn"
$config = @'
{;; Logseq App-Level Config - Endstate Seed

 ;; Preferred date format
 :journal/page-title-format "yyyy-MM-dd"

 ;; Preferred file format
 :preferred-format :markdown

 ;; Feature flags
 :feature/enable-journals? true
 :feature/enable-whiteboards? true

 ;; Editor settings
 :editor/logical-outdenting? true
 :editor/preferred-pasting-file? true

 ;; UI preferences
 :ui/show-brackets? true
 :ui/enable-tooltip? true

 ;; Default home page
 :default-home {:page "Contents"}

 ;; Shortcuts
 :shortcuts
 {:editor/new-block "enter"
  :editor/indent "tab"
  :editor/outdent "shift+tab"
  :ui/toggle-left-sidebar "ctrl+\\"
  :ui/toggle-right-sidebar "ctrl+shift+\\"
  :go/search "ctrl+k"
  :go/journals "alt+j"}

 ;; Export settings
 :export/bullet-indentation :four-spaces

 ;; Graph view
 :graph/settings
 {:builtin-pages? false
  :journal? false
  :orphan-pages? true}}
'@
$config | Set-Content -Path $configPath -Encoding UTF8
Write-Pass "config.edn written to: $configPath"

# ============================================================================
# PREFERENCES.JSON
# ============================================================================
Write-Step "Writing preferences.json..."

$prefsPath = Join-Path $logseqDir "preferences.json"
$prefs = @{
    theme = "dark"
    ui_font_family = "Inter"
    ui_font_size = 16
    editor_font_family = "JetBrains Mono"
    editor_font_size = 14
    show_brackets = $true
    enable_tooltip = $true
    preferred_language = "en"
    preferred_workflow = "now"
    preferred_format = "markdown"
    enable_journals = $true
    enable_all_pages_public = $false
    auto_expand_block_refs = $true
    enable_git_auto_push = $false
}
$prefs | ConvertTo-Json -Depth 5 | Set-Content -Path $prefsPath -Encoding UTF8
Write-Pass "preferences.json written to: $prefsPath"

# ============================================================================
# POST-SEED DIAGNOSTIC
# ============================================================================
Write-Host ""
Write-Step "Post-seed diagnostic:"
$seededFiles = @($configPath, $prefsPath)
foreach ($f in $seededFiles) {
    $exists = Test-Path $f
    $size = if ($exists) { (Get-Item $f).Length } else { 'N/A' }
    Write-Host "  $f exists=$exists size=$size" -ForegroundColor Gray
}

# ============================================================================
# SUMMARY
# ============================================================================
Write-Host ""
Write-Host "=" * 60 -ForegroundColor Cyan
Write-Host " Logseq Configuration Seeding Complete" -ForegroundColor Cyan
Write-Host "=" * 60 -ForegroundColor Cyan
Write-Host ""

Write-Step "Files created:"
foreach ($f in $seededFiles) { Write-Host "  - $f" -ForegroundColor Gray }
Write-Host ""

Write-Pass "Seeding complete"
Write-Host ""
exit 0
