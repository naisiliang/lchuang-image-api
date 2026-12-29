# CI-only offline Windows install and upgrade test.
param([Parameter(Mandatory=$true)][string]$Stage)
$ErrorActionPreference='Stop'
$Stage=[IO.Path]::GetFullPath($Stage)
$temp=Join-Path ([IO.Path]::GetTempPath()) ('lchuang-installer-'+[Guid]::NewGuid().ToString('N'))
$cfg=Join-Path $temp ('config '+[char]0x914D+[char]0x7F6E);$skills=Join-Path $temp 'skills';[IO.Directory]::CreateDirectory($cfg)|Out-Null
$priorCodexHome=$env:CODEX_HOME
try {
 $env:CODEX_HOME=Join-Path $temp 'codex-home';[IO.Directory]::CreateDirectory($env:CODEX_HOME)|Out-Null
 $config=Join-Path $cfg 'config.toml';$auth=Join-Path $cfg 'auth.json'
 [IO.File]::WriteAllText($config,"model_provider = `"openai`"`n[model_providers.lchuang]`nbase_url = `"https://example.invalid/v1`"`n",[Text.UTF8Encoding]::new($false))
 [IO.File]::WriteAllText($auth,'{"auth_mode":"apikey","OPENAI_API_KEY":"offline-test-key"}',[Text.UTF8Encoding]::new($false))
 $cfgHash=(Get-FileHash -LiteralPath $config).Hash;$authHash=(Get-FileHash -LiteralPath $auth).Hash
 $installer=Join-Path $Stage 'install.ps1';$target=Join-Path $skills 'lchuang-image-api'
 $expectedVersion=(Get-Content -LiteralPath (Join-Path $Stage 'lchuang-image-api\VERSION') -Raw).Trim()
 function AssertOfflineSurface([string]$Exe,[string]$SkillDir,[string]$Expected){
  $reported=& $Exe version;if($LASTEXITCODE -ne 0 -or $reported -cne $Expected){throw 'installed executable version mismatch'}
  $doctorOutput=& $Exe doctor --skill-dir $SkillDir;if($LASTEXITCODE -ne 0){throw 'installed offline doctor failed'}
  $doctor=$doctorOutput | Out-String | ConvertFrom-Json
  if($doctor.status -cne 'PASS' -or $doctor.network_request -ne $false){throw 'doctor was not an offline PASS'}
  $capOutput=& $Exe capabilities --skill-dir $SkillDir --model gpt-image-2;if($LASTEXITCODE -ne 0){throw 'capabilities command failed'}
  $cap=$capOutput | Out-String | ConvertFrom-Json
  if($cap.model -cne 'gpt-image-2' -or $cap.capability.family -cne 'openai' -or $cap.network_request -ne $false){throw 'capabilities output mismatch'}
 }
 & $installer -ConfigPath $cfg -SkillsDir $skills -ImageProvider lchuang -ApproveGateway -NonInteractive
 $exe=Join-Path $target 'bin\lchuang-image.exe'
 AssertOfflineSurface $exe $target $expectedVersion
 & $exe plan --prompt 'offline test' --model gpt-image-future-test;if($LASTEXITCODE -ne 0){throw 'GPT dry plan failed'}
 & $exe plan --prompt 'offline test' --model gemini-nano-banana-3 --ratio '9:16' --resolution '4K';if($LASTEXITCODE -ne 0){throw 'Gemini dry plan failed'}
 $local=Join-Path $target 'config.local.json';[IO.File]::WriteAllText($local,'{"defaults":{"format":"jpeg"}}',[Text.UTF8Encoding]::new($false))
 $marker=Join-Path $target 'rollback-fixture.txt';[IO.File]::WriteAllText($marker,'old installation marker',[Text.UTF8Encoding]::new($false))
 & $installer -ConfigPath $cfg -SkillsDir $skills -ImageProvider lchuang -ApproveGateway -NonInteractive
 AssertOfflineSurface $exe $target $expectedVersion
 if(-not (Test-Path -LiteralPath $local)){throw 'upgrade lost local config'}
 if((Get-FileHash -LiteralPath $config).Hash -ne $cfgHash -or (Get-FileHash -LiteralPath $auth).Hash -ne $authHash){throw 'installer changed Codex credentials/config'}
 $failed=$false;try{& $installer -ConfigPath (Join-Path $temp 'missing.toml') -SkillsDir $skills -ApproveGateway -NonInteractive}catch{$failed=$true}
 if(-not $failed){throw 'bad config did not abort'}
 & $exe doctor;if($LASTEXITCODE -ne 0){throw 'old install not preserved'}
 # Upgrade without repeating custom path/provider; stored binding must be preserved.
 $bindingFile=Join-Path $target 'config-paths.json'
 $legacyBinding=Get-Content -LiteralPath $bindingFile -Raw | ConvertFrom-Json
 $utf8Binding=Get-Content -LiteralPath $bindingFile -Raw -Encoding UTF8 | ConvertFrom-Json
 Write-Host "DIAG binding encoding legacy_config_match=$($legacyBinding.ConfigTomlPath -ceq $config) legacy_auth_match=$($legacyBinding.AuthJsonPath -ceq $auth) utf8_config_match=$($utf8Binding.ConfigTomlPath -ceq $config) utf8_auth_match=$($utf8Binding.AuthJsonPath -ceq $auth)"
 if($utf8Binding.ConfigTomlPath -cne $config -or $utf8Binding.AuthJsonPath -cne $auth -or $utf8Binding.ImageProvider -cne 'lchuang'){throw 'Persisted UTF8 binding differs before upgrade'}

 & $installer -SkillsDir $skills -ApproveGateway -NonInteractive
 $binding=Get-Content -LiteralPath (Join-Path $target 'config-paths.json') -Raw -Encoding UTF8 | ConvertFrom-Json
 if($binding.ConfigTomlPath -ine $config -or $binding.AuthJsonPath -ine $auth -or $binding.ImageProvider -cne 'lchuang'){throw 'upgrade did not retain binding'}
 $backupRoot=Join-Path (Split-Path -Parent $skills) 'lchuang-skill-backups'
 $backup=Get-ChildItem -LiteralPath $backupRoot -Directory | Where-Object {Test-Path -LiteralPath (Join-Path $_.FullName 'rollback-fixture.txt')} | Sort-Object LastWriteTime -Descending | Select-Object -First 1
 if(-not $backup -or -not (Test-Path -LiteralPath (Join-Path $backup.FullName 'rollback-fixture.txt'))){throw 'upgrade backup did not preserve prior installation'}
 function global:Read-Host([string]$Prompt){return 'YES'}
 try{& (Join-Path $Stage 'rollback.ps1') -SkillsDir $skills -BackupPath $backup.FullName}finally{Remove-Item Function:\Read-Host -ErrorAction SilentlyContinue}
 if(-not (Test-Path -LiteralPath $marker)){throw 'rollback did not restore prior installation'}
 AssertOfflineSurface $exe $target $expectedVersion
 Write-Host 'SMOKE: staged upgrade and explicit rollback passed.'
 $independentDir=Join-Path $temp ('independent '+[char]0x914D+[char]0x7F6E);[IO.Directory]::CreateDirectory($independentDir)|Out-Null
 $independent=Join-Path $independentDir 'user config.json';$independentSkills=Join-Path $temp 'independent-skills'
 [IO.File]::WriteAllText($independent,'{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"offline-independent-test"}}',[Text.UTF8Encoding]::new($false))
 $independentHash=(Get-FileHash -LiteralPath $independent -Algorithm SHA256).Hash
 $missingCodex=Join-Path $independentDir 'missing.toml'
 Write-Host 'SMOKE: independent install with missing Codex files and explicit JSON source.'
 $parsedIndependent=Get-Content -LiteralPath $independent -Raw -Encoding UTF8 | ConvertFrom-Json
 Write-Host "DIAG full sequence fixture bytes=$((Get-Item -LiteralPath $independent).Length) common_url=$([bool]$parsedIndependent.gateway.base_url) common_key=$([bool]$parsedIndependent.gateway.api_key)"
 if(-not $parsedIndependent.gateway.base_url -or -not $parsedIndependent.gateway.api_key){throw 'Independent test fixture is incomplete before installer invocation'}

 & $installer -ConfigPath $missingCodex -SkillsDir $independentSkills -LocalConfigPath $independent -ApproveGateway -NonInteractive
 $independentTarget=Join-Path $independentSkills 'lchuang-image-api'
 $independentLocal=Join-Path $independentTarget 'config.local.json'
 $independentExe=Join-Path $independentTarget 'bin\lchuang-image.exe'
 function AssertIndependentInstall {
  $independentBinding=Get-Content -LiteralPath (Join-Path $independentTarget 'config-paths.json') -Raw -Encoding UTF8 | ConvertFrom-Json
  if($independentBinding.ConfigTomlPath -cne $missingCodex -or $independentBinding.AuthJsonPath -cne (Join-Path $independentDir 'auth.json')){throw 'Independent Unicode binding changed'}
  if(-not [IO.File]::Exists($independentLocal) -or (Get-FileHash -LiteralPath $independentLocal -Algorithm SHA256).Hash -ne $independentHash){throw 'independent config not imported exactly'}
  $doctorOutput=& $independentExe doctor --skill-dir $independentTarget
  if($LASTEXITCODE -ne 0){throw 'independent doctor failed'}
  $doctor=$doctorOutput | Out-String | ConvertFrom-Json
  if($doctor.status -cne 'PASS' -or $doctor.network_request -ne $false -or @($doctor.gateways).Count -ne 2){throw 'independent doctor returned wrong status'}
  foreach($gateway in $doctor.gateways){if($gateway.base_url -cne 'https://independent.invalid/v1' -or $gateway.source -cne 'Skill config.local.json' -or $gateway.key_source -cne 'Skill config.local.json' -or -not $gateway.approved){throw 'independent gateway not used'}}
  $capOutput=& $independentExe capabilities --skill-dir $independentTarget --model gemini-nano-banana-3
  if($LASTEXITCODE -ne 0){throw 'independent capabilities command failed'}
  $cap=$capOutput | Out-String | ConvertFrom-Json
  if($cap.model -cne 'gemini-nano-banana-3' -or $cap.capability.family -cne 'gemini' -or $cap.network_request -ne $false){throw 'independent Gemini capabilities output mismatch'}
 }
 AssertIndependentInstall
 Write-Host 'SMOKE: independent upgrade retains local JSON and missing Codex binding.'
 & $installer -SkillsDir $independentSkills -ApproveGateway -NonInteractive
 AssertIndependentInstall
 Write-Host 'SMOKE: missing and invalid explicit JSON must not replace the installed skill.'
 $badLocal=Join-Path $independentDir 'invalid.json'
 [IO.File]::WriteAllText($badLocal,'{"gateway":{"base_url":"https://first.invalid/v1","base_url":"https://second.invalid/v1"}}',[Text.UTF8Encoding]::new($false))
 foreach($bad in @((Join-Path $independentDir 'missing.json'),$badLocal)){
  $failed=$false
  try{& $installer -SkillsDir $independentSkills -LocalConfigPath $bad -ApproveGateway -NonInteractive}catch{$failed=$true}
  if(-not $failed){throw 'bad explicit config did not abort'}
  AssertIndependentInstall
 }
 if((Get-FileHash -LiteralPath $independent -Algorithm SHA256).Hash -ne $independentHash){throw 'independent source changed'}
 if((Get-FileHash -LiteralPath $config).Hash -ne $cfgHash -or (Get-FileHash -LiteralPath $auth).Hash -ne $authHash){throw 'installer changed Codex credentials/config'}
 Write-Host 'WINDOWS INSTALL SMOKE: PASS'
}finally{[Environment]::SetEnvironmentVariable('CODEX_HOME',$priorCodexHome,'Process');Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue}
