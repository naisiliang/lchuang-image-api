param([Parameter(Mandatory=$true)][string]$SkillsDir,[string]$BackupPath='', [switch]$Uninstall)
$ErrorActionPreference='Stop'
$SkillsDir=[IO.Path]::GetFullPath($SkillsDir);$target=Join-Path $SkillsDir 'lchuang-image-api';$backupRoot=Join-Path (Split-Path -Parent $SkillsDir) 'lchuang-skill-backups'
if(-not $Uninstall){if(-not $BackupPath){throw "Specify -BackupPath from $backupRoot"};$BackupPath=[IO.Path]::GetFullPath($BackupPath);if(-not $BackupPath.StartsWith($backupRoot+[IO.Path]::DirectorySeparatorChar,[StringComparison]::OrdinalIgnoreCase) -or -not(Test-Path -LiteralPath (Join-Path $BackupPath 'SKILL.md'))){throw 'Invalid backup.'}}
if((Read-Host 'Close Codex first. Type YES to confirm rollback/uninstall') -cne 'YES'){throw 'Cancelled.'}
[IO.Directory]::CreateDirectory($backupRoot)|Out-Null;$saved=Join-Path $backupRoot ('archive-'+[Guid]::NewGuid().ToString('N'));$moved=$false
try{if(Test-Path -LiteralPath $target){Move-Item -LiteralPath $target -Destination $saved;$moved=$true};if(-not $Uninstall){Move-Item -LiteralPath $BackupPath -Destination $target};Write-Host "Previous installation archived at $saved"}catch{if($moved -and -not(Test-Path -LiteralPath $target)){Move-Item -LiteralPath $saved -Destination $target};throw}
