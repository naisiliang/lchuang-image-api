# CI-only offline Windows install and upgrade test.
param([Parameter(Mandatory=$true)][string]$Stage)
$ErrorActionPreference='Stop'
$Stage=[IO.Path]::GetFullPath($Stage)
# Fresh same-version host for each installer invocation, matching a real CLI install.
$testHostExe=(Get-Process -Id $PID).Path
if(-not [IO.File]::Exists($testHostExe)){throw 'Cannot identify PowerShell executable'}
Write-Host "DIAG isolated harness PowerShell=$($PSVersionTable.PSVersion) script_sha=$((Get-FileHash -LiteralPath $PSCommandPath).Hash)"
function Invoke-IsolatedInstaller {
 param([Parameter(Mandatory=$true)][string[]]$InstallArgs)
 $localIndex=[Array]::IndexOf($InstallArgs,'-LocalConfigPath')
 if($localIndex -ge 0){
  $selected=$InstallArgs[$localIndex+1]
  if([IO.File]::Exists($selected)){
   Write-Host "DIAG child input explicit_local=True bytes=$((Get-Item -LiteralPath $selected).Length)"
  }else{Write-Host 'DIAG child input explicit_local=True missing=True'}
 }else{Write-Host 'DIAG child input explicit_local=False'}
 & $testHostExe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $installer @InstallArgs
 $nativeExit=$LASTEXITCODE
 Write-Host "DIAG child installer exit=$nativeExit"
 if($nativeExit -ne 0){throw "Installer child exited with code $nativeExit"}
}

$temp=Join-Path ([IO.Path]::GetTempPath()) ('lchuang-installer-'+[Guid]::NewGuid().ToString('N'))
$cfg=Join-Path $temp ('config '+[char]0x914D+[char]0x7F6E);$skills=Join-Path $temp 'skills';[IO.Directory]::CreateDirectory($cfg)|Out-Null
try {
 $config=Join-Path $cfg 'config.toml';$auth=Join-Path $cfg 'auth.json'
 [IO.File]::WriteAllText($config,"model_provider = `"openai`"`n[model_providers.lchuang]`nbase_url = `"https://example.invalid/v1`"`n",[Text.UTF8Encoding]::new($false))
 [IO.File]::WriteAllText($auth,'{"auth_mode":"apikey","OPENAI_API_KEY":"offline-test-key"}',[Text.UTF8Encoding]::new($false))
 $cfgHash=(Get-FileHash -LiteralPath $config).Hash;$authHash=(Get-FileHash -LiteralPath $auth).Hash
 $installer=Join-Path $Stage 'install.ps1';$target=Join-Path $skills 'lchuang-image-api'
 Invoke-IsolatedInstaller -InstallArgs @('-ConfigPath',$cfg,'-SkillsDir',$skills,'-ImageProvider','lchuang','-ApproveGateway','-NonInteractive')
 $exe=Join-Path $target 'bin\lchuang-image.exe'
 & $exe plan --prompt 'offline test' --model gpt-image-future-test;if($LASTEXITCODE -ne 0){throw 'GPT dry plan failed'}
 & $exe plan --prompt 'offline test' --model gemini-nano-banana-3 --ratio '9:16' --resolution '4K';if($LASTEXITCODE -ne 0){throw 'Gemini dry plan failed'}
 $local=Join-Path $target 'config.local.json';[IO.File]::WriteAllText($local,'{"defaults":{"format":"jpeg"}}',[Text.UTF8Encoding]::new($false))
 Invoke-IsolatedInstaller -InstallArgs @('-ConfigPath',$cfg,'-SkillsDir',$skills,'-ImageProvider','lchuang','-ApproveGateway','-NonInteractive')
 if(-not (Test-Path -LiteralPath $local)){throw 'upgrade lost local config'}
 if((Get-FileHash -LiteralPath $config).Hash -ne $cfgHash -or (Get-FileHash -LiteralPath $auth).Hash -ne $authHash){throw 'installer changed Codex credentials/config'}
 $failed=$false;try{Invoke-IsolatedInstaller -InstallArgs @('-ConfigPath',(Join-Path $temp 'missing.toml'),'-SkillsDir',$skills,'-ApproveGateway','-NonInteractive')}catch{$failed=$true}
 if(-not $failed){throw 'bad config did not abort'}
 & $exe doctor;if($LASTEXITCODE -ne 0){throw 'old install not preserved'}
 # Upgrade without repeating custom path/provider; stored binding must be preserved.
 $bindingFile=Join-Path $target 'config-paths.json'
 $legacyBinding=Get-Content -LiteralPath $bindingFile -Raw | ConvertFrom-Json
 $utf8Binding=Get-Content -LiteralPath $bindingFile -Raw -Encoding UTF8 | ConvertFrom-Json
 Write-Host "DIAG binding encoding legacy_config_match=$($legacyBinding.ConfigTomlPath -ceq $config) legacy_auth_match=$($legacyBinding.AuthJsonPath -ceq $auth) utf8_config_match=$($utf8Binding.ConfigTomlPath -ceq $config) utf8_auth_match=$($utf8Binding.AuthJsonPath -ceq $auth)"
 if($utf8Binding.ConfigTomlPath -cne $config -or $utf8Binding.AuthJsonPath -cne $auth -or $utf8Binding.ImageProvider -cne 'lchuang'){throw 'Persisted UTF8 binding differs before upgrade'}

 Invoke-IsolatedInstaller -InstallArgs @('-SkillsDir',$skills,'-ApproveGateway','-NonInteractive')
 $binding=Get-Content -LiteralPath (Join-Path $target 'config-paths.json') -Raw -Encoding UTF8 | ConvertFrom-Json
 if($binding.ConfigTomlPath -ine $config -or $binding.AuthJsonPath -ine $auth -or $binding.ImageProvider -cne 'lchuang'){throw 'upgrade did not retain binding'}
 $independentDir=Join-Path $temp ('independent '+[char]0x914D+[char]0x7F6E);[IO.Directory]::CreateDirectory($independentDir)|Out-Null
 $independent=Join-Path $independentDir 'user config.json';$independentSkills=Join-Path $temp 'independent-skills'
 [IO.File]::WriteAllText($independent,'{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"offline-independent-test"}}',[Text.UTF8Encoding]::new($false))
 $independentHash=(Get-FileHash -LiteralPath $independent -Algorithm SHA256).Hash
 $missingCodex=Join-Path $independentDir 'missing.toml'
 Write-Host 'SMOKE: independent install with missing Codex files and explicit JSON source.'
 $parsedIndependent=Get-Content -LiteralPath $independent -Raw -Encoding UTF8 | ConvertFrom-Json
 Write-Host "DIAG full sequence fixture bytes=$((Get-Item -LiteralPath $independent).Length) common_url=$([bool]$parsedIndependent.gateway.base_url) common_key=$([bool]$parsedIndependent.gateway.api_key)"
 if(-not $parsedIndependent.gateway.base_url -or -not $parsedIndependent.gateway.api_key){throw 'Independent test fixture is incomplete before installer invocation'}

 Invoke-IsolatedInstaller -InstallArgs @('-ConfigPath',$missingCodex,'-SkillsDir',$independentSkills,'-LocalConfigPath',$independent,'-ApproveGateway','-NonInteractive')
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
 }
 AssertIndependentInstall
 Write-Host 'SMOKE: independent upgrade retains local JSON and missing Codex binding.'
 Invoke-IsolatedInstaller -InstallArgs @('-SkillsDir',$independentSkills,'-ApproveGateway','-NonInteractive')
 AssertIndependentInstall
 Write-Host 'SMOKE: missing and invalid explicit JSON must not replace the installed skill.'
 $badLocal=Join-Path $independentDir 'invalid.json'
 [IO.File]::WriteAllText($badLocal,'{"gateway":{"base_url":"https://first.invalid/v1","base_url":"https://second.invalid/v1"}}',[Text.UTF8Encoding]::new($false))
 foreach($bad in @((Join-Path $independentDir 'missing.json'),$badLocal)){
  $failed=$false
  try{Invoke-IsolatedInstaller -InstallArgs @('-SkillsDir',$independentSkills,'-LocalConfigPath',$bad,'-ApproveGateway','-NonInteractive')}catch{$failed=$true}
  if(-not $failed){throw 'bad explicit config did not abort'}
  AssertIndependentInstall
 }
 if((Get-FileHash -LiteralPath $independent -Algorithm SHA256).Hash -ne $independentHash){throw 'independent source changed'}
 if((Get-FileHash -LiteralPath $config).Hash -ne $cfgHash -or (Get-FileHash -LiteralPath $auth).Hash -ne $authHash){throw 'installer changed Codex credentials/config'}
 Write-Host 'WINDOWS INSTALL SMOKE: PASS'
}finally{Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue}
