[CmdletBinding()]
param([string]$ConfigPath='', [string]$AuthPath='', [string]$SkillsDir='', [string]$ImageProvider='', [string]$LocalConfigPath='', [switch]$ApproveGateway, [switch]$NonInteractive)
$ErrorActionPreference='Stop'
$source=Join-Path $PSScriptRoot 'lchuang-image-api'
if (-not (Test-Path -LiteralPath (Join-Path $source 'bin\lchuang-image.exe') -PathType Leaf)) { throw 'Missing standalone executable. Download the Windows release ZIP, not source ZIP.' }
$codexHome=if($env:CODEX_HOME){$env:CODEX_HOME}else{Join-Path $HOME '.codex'}
# Use exact file-to-file copy and verify imported bytes before invoking the core.
function ImportLocalConfig([string]$inputPath, [string]$destination){
 $full=[IO.Path]::GetFullPath($inputPath.Trim().Trim('"'))
 if(-not [IO.File]::Exists($full)){throw 'Independent config file not found; previous version untouched.'}
 [IO.File]::Copy($full,$destination,$true)
 if(-not [IO.File]::Exists($destination) -or (Get-FileHash -LiteralPath $full -Algorithm SHA256).Hash -ne (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash){throw 'Independent config import verification failed; previous version untouched.'}
}
function NormalizeConfig([string]$p){$p=[IO.Path]::GetFullPath($p.Trim().Trim('"'));if(Test-Path -LiteralPath $p -PathType Container){return Join-Path $p 'config.toml'};return $p}
if(-not $SkillsDir){$legacy=Join-Path $codexHome 'skills';$new=Join-Path $HOME '.agents\skills';$SkillsDir=if(Test-Path -LiteralPath (Join-Path $legacy 'lchuang-image-api')){$legacy}else{$new};if(-not $NonInteractive){$v=Read-Host "Actual Codex skills parent directory (Enter = $SkillsDir)";if($v.Trim()){$SkillsDir=$v.Trim().Trim('"')}}}
$SkillsDir=[IO.Path]::GetFullPath($SkillsDir.Trim().Trim('"'))
$parent=Split-Path -Parent $SkillsDir
if(-not $parent){throw 'Select a real skills directory, not a drive root.'}
$target=Join-Path $SkillsDir 'lchuang-image-api'
# Upgrade defaults to the existing binding, rather than guessing a new CODEX_HOME.
$oldBinding=$null;$oldBindingPath=Join-Path $target 'config-paths.json'
if(Test-Path -LiteralPath $oldBindingPath -PathType Leaf){try{$oldBinding=Get-Content -LiteralPath $oldBindingPath -Raw | ConvertFrom-Json}catch{Write-Warning 'Previous binding is invalid; choose configuration paths explicitly.'}}
if(-not $ConfigPath){$ConfigPath=if($oldBinding -and $oldBinding.ConfigTomlPath){[string]$oldBinding.ConfigTomlPath}else{Join-Path $codexHome 'config.toml'};if(-not $NonInteractive){$v=Read-Host "Codex directory or config.toml (Enter = $ConfigPath)";if($v.Trim()){$ConfigPath=$v.Trim().Trim('"')}}}
$ConfigPath=NormalizeConfig $ConfigPath
$sameBinding=$false;if($oldBinding -and $oldBinding.ConfigTomlPath){try{$sameBinding=($ConfigPath -ieq (NormalizeConfig ([string]$oldBinding.ConfigTomlPath)))}catch{}}
if(-not $AuthPath){$AuthPath=if($sameBinding -and $oldBinding.AuthJsonPath){[string]$oldBinding.AuthJsonPath}else{Join-Path (Split-Path -Parent $ConfigPath) 'auth.json'}}
$AuthPath=[IO.Path]::GetFullPath($AuthPath.Trim().Trim('"'))
if(-not $PSBoundParameters.ContainsKey('ImageProvider') -and $sameBinding -and $oldBinding.ImageProvider){$ImageProvider=[string]$oldBinding.ImageProvider}
$otherRoots=@((Join-Path $HOME '.agents\skills'),(Join-Path $codexHome 'skills'),(Join-Path (Split-Path -Parent $ConfigPath) 'skills')) | Select-Object -Unique
foreach($r in $otherRoots){$other=Join-Path $r 'lchuang-image-api';if(([IO.Path]::GetFullPath($other)) -ne $target -and (Test-Path -LiteralPath $other)){Write-Warning "Another installation exists: $other. Choose its parent to upgrade, or archive it manually to avoid duplicate skill names.";if(-not $NonInteractive){if((Read-Host 'Continue installing at selected directory? Type YES') -cne 'YES'){throw 'Cancelled; existing skills unchanged.'}}else{throw 'Duplicate skill installation detected; resolve manually.'}}}
$stageRoot=Join-Path $parent 'lchuang-install-staging';$backupRoot=Join-Path $parent 'lchuang-skill-backups';[IO.Directory]::CreateDirectory($stageRoot)|Out-Null;[IO.Directory]::CreateDirectory($backupRoot)|Out-Null;[IO.Directory]::CreateDirectory($SkillsDir)|Out-Null
$stage=Join-Path $stageRoot ([Guid]::NewGuid().ToString('N'));$backup=$null;$oldMoved=$false;$installed=$false
try{
 Copy-Item -LiteralPath $source -Destination $stage -Recurse
 foreach($file in @('config.local.json','registry\user-models.json')){if(Test-Path -LiteralPath (Join-Path $target $file) -PathType Leaf){Copy-Item -LiteralPath (Join-Path $target $file) -Destination (Join-Path $stage $file) -Force}}
 $stageLocal=Join-Path $stage 'config.local.json'
 if($LocalConfigPath){$LocalConfigPath=[IO.Path]::GetFullPath($LocalConfigPath.Trim().Trim('"'));ImportLocalConfig $LocalConfigPath $stageLocal}
 $exe=Join-Path $stage 'bin\lchuang-image.exe';$expectedVersion=(Get-Content -LiteralPath (Join-Path $stage 'VERSION') -Raw).Trim();$actualVersion=(& $exe version);if($LASTEXITCODE -ne 0 -or $actualVersion -cne $expectedVersion){throw 'Executable cannot run or version does not match package.'}
 Write-Host 'No requests are sent during installation. Approve ONLY gateway URLs belonging to your API key.' -ForegroundColor Cyan
 while($true){
  $argList=@('bind','--skill-dir',$stage,'--config',$ConfigPath,'--auth',$AuthPath);if($ImageProvider){$argList+=@('--image-provider',$ImageProvider)};if($ApproveGateway){$argList+='--yes'}
  if($NonInteractive -and -not $ApproveGateway){throw 'NonInteractive requires explicit ApproveGateway.'}
  & $exe @argList
  if($LASTEXITCODE -eq 0){break}
  if($NonInteractive){throw 'Offline gateway validation failed; previous version untouched.'}
  Write-Host '[R] select config again  [A] custom auth  [P] image provider  [C] independent config JSON  [D] clear staged local config  [Q] quit'
  $a=(Read-Host 'Choose R/A/P/C/D/Q').Trim().ToUpperInvariant();switch($a){'Q'{throw 'Cancelled; previous version untouched.'};'A'{$AuthPath=[IO.Path]::GetFullPath((Read-Host 'auth.json full path').Trim().Trim('"'))};'P'{$ImageProvider=(Read-Host 'Provider name or blank to follow Codex').Trim()};'C'{$p=(Read-Host 'Existing independent config.local.json full path').Trim().Trim('"');if(Test-Path -LiteralPath $p -PathType Leaf){ImportLocalConfig $p $stageLocal}else{Write-Warning 'File not found.'}};'D'{Remove-Item -LiteralPath (Join-Path $stage 'config.local.json') -Force -ErrorAction SilentlyContinue};default{$ConfigPath=NormalizeConfig (Read-Host 'Codex config directory or full path');$AuthPath=Join-Path (Split-Path -Parent $ConfigPath) 'auth.json';$ImageProvider=''}}
 }
 & $exe doctor --skill-dir $stage;if($LASTEXITCODE -ne 0){throw 'Staged doctor failed; previous version untouched.'}
 if($LocalConfigPath -and $NonInteractive){if(-not [IO.File]::Exists($stageLocal) -or (Get-FileHash -LiteralPath $LocalConfigPath -Algorithm SHA256).Hash -ne (Get-FileHash -LiteralPath $stageLocal -Algorithm SHA256).Hash){throw 'Staged independent config changed unexpectedly; previous version untouched.'}}
 if(Test-Path -LiteralPath $target){$backup=Join-Path $backupRoot ('lchuang-image-api-'+(Get-Date -Format yyyyMMdd-HHmmss)+'-'+[Guid]::NewGuid().ToString('N').Substring(0,8));Move-Item -LiteralPath $target -Destination $backup;$oldMoved=$true}
 Move-Item -LiteralPath $stage -Destination $target;$installed=$true
 & (Join-Path $target 'bin\lchuang-image.exe') doctor --skill-dir $target;if($LASTEXITCODE -ne 0){throw 'Installed doctor failed.'}
 Write-Host "LCHUANG-IMAGE-API v$expectedVersion INSTALL: PASS" -ForegroundColor Green
 Write-Host "Installed: $target";if($backup){Write-Host "Backup: $backup"};Write-Host 'No Codex config/auth files changed. Open a new Codex session and invoke $lchuang-image-api.'
}catch{if($installed -and (Test-Path -LiteralPath $target)){Remove-Item -LiteralPath $target -Recurse -Force};if($oldMoved -and (Test-Path -LiteralPath $backup)){Move-Item -LiteralPath $backup -Destination $target};throw}
finally{if(Test-Path -LiteralPath $stage){Remove-Item -LiteralPath $stage -Recurse -Force}}
