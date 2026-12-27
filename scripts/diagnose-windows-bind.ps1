# Offline diagnostics only. All inputs are synthetic. Never use real credentials.
param([Parameter(Mandatory=$true)][string]$Exe,[Parameter(Mandatory=$true)][string]$Label,[string]$Stage='')
$ErrorActionPreference='Stop'
if(Test-Path Variable:PSNativeCommandUseErrorActionPreference){$PSNativeCommandUseErrorActionPreference=$false}
$Exe=[IO.Path]::GetFullPath($Exe)
$temp=Join-Path ([IO.Path]::GetTempPath()) ('lchuang-bind-diag-'+[Guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($temp)|Out-Null
$results=@()
$old=$env:LCHUANG_INSTALL_DIAGNOSTICS
$env:LCHUANG_INSTALL_DIAGNOSTICS='1'
try{
 Write-Host "DIAG executable $Label SHA256=$((Get-FileHash -LiteralPath $Exe).Hash)"
 & $Exe version
 if($LASTEXITCODE -ne 0){throw 'Executable version failed'}
 foreach($case in @('complete-no-bom','complete-bom','defaults-only','provider-specific','complete-python')){
  $dir=Join-Path $temp $case
  [IO.Directory]::CreateDirectory($dir)|Out-Null
  $root=Join-Path $dir ('skill '+[char]0x914D+[char]0x7F6E)
  [IO.Directory]::CreateDirectory($root)|Out-Null
  $src=Join-Path $dir 'user config.json'
  $fixture=switch($case){
   'defaults-only'{'{"defaults":{"format":"jpeg"}}'}
   'provider-specific'{'{"providers":{"openai":{"base_url":"https://independent.invalid/v1","api_key":"synthetic-only"},"gemini":{"base_url":"https://independent.invalid/v1","api_key":"synthetic-only"}}}'}
   default{'{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"synthetic-only"}}'}
  }
  [IO.File]::WriteAllText($src,$fixture,[Text.UTF8Encoding]::new($case -eq 'complete-bom'))
  $parsed=Get-Content -LiteralPath $src -Raw -Encoding UTF8|ConvertFrom-Json
  Write-Host "DIAG fixture=$case bytes=$((Get-Item -LiteralPath $src).Length) common_url=$([bool]$parsed.gateway.base_url) common_key=$([bool]$parsed.gateway.api_key) providers=$([bool]$parsed.providers)"
  $missing=Join-Path $dir 'missing.toml';$auth=Join-Path $dir 'missing-auth.json'
  $argv=@('bind','--skill-dir',$root,'--config',$missing,'--auth',$auth,'--yes','--local-config',$src)
  if($case -eq 'complete-python'){
   & python -c "import subprocess,sys; sys.exit(subprocess.call(sys.argv[1:]))" $Exe @argv
  }else{& $Exe @argv}
  $code=$LASTEXITCODE
  $expected=($case -ne 'defaults-only')
  $ok=(($code -eq 0) -eq $expected)
  if($code -eq 0){
   $local=Join-Path $root 'config.local.json'
   $ok=$ok -and [IO.File]::Exists($local)
   if($ok){$ok=((Get-FileHash -LiteralPath $local).Hash -eq (Get-FileHash -LiteralPath $src).Hash)}
  }
  Write-Host "DIAG result fixture=$case exit=$code expected_success=$expected pass=$ok"
  $results+= [pscustomobject]@{case=$case;passed=$ok}
 }
 if($Stage){
  $dir=Join-Path $temp 'installer'
  [IO.Directory]::CreateDirectory($dir)|Out-Null
  $src=Join-Path $dir 'user config.json'
  [IO.File]::WriteAllText($src,'{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"synthetic-only"}}',[Text.UTF8Encoding]::new($false))
  $skills=Join-Path $dir 'skills'
  $ok=$false
  try{
   & (Join-Path $Stage 'install.ps1') -ConfigPath (Join-Path $dir 'missing.toml') -SkillsDir $skills -LocalConfigPath $src -ApproveGateway -NonInteractive
   $target=Join-Path $skills 'lchuang-image-api'
   $local=Join-Path $target 'config.local.json'
   $ok=[IO.File]::Exists($local) -and ((Get-FileHash -LiteralPath $src).Hash -eq (Get-FileHash -LiteralPath $local).Hash)
  }catch{Write-Host 'DIAG installer failed (see native diagnostic lines above).'}
  Write-Host "DIAG result fixture=installer pass=$ok"
  $results+=[pscustomobject]@{case='installer';passed=$ok}
 }
 $results|Format-Table -AutoSize|Out-Host
 if(@($results|Where-Object {-not $_.passed}).Count -gt 0){exit 1}
 exit 0
}finally{
 $env:LCHUANG_INSTALL_DIAGNOSTICS=$old
 Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue
}
