$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$sourceTree = Join-Path $root '.build-cache/openharmony-source-example'
$probe = Join-Path $sourceTree 'example'

# Preserve the example's relative dependency on the d2 module and build task.
$files = @(git -C $root ls-files -- example d2 engine hvigor/d2-engine.ts)
if ($LASTEXITCODE -ne 0 -or $files.Count -eq 0) { throw '找不到示例工程和库的源码文件。' }
foreach ($path in $files) {
  $target = Join-Path $sourceTree $path
  New-Item -ItemType Directory -Path (Split-Path -Parent $target) -Force | Out-Null
  Copy-Item -LiteralPath (Join-Path $root $path) -Destination $target -Force
}

$profilePath = Join-Path $probe 'build-profile.json5'
$profile = Get-Content -Raw -LiteralPath $profilePath | ConvertFrom-Json
$product = $profile.app.products[0]
$product.runtimeOS = 'OpenHarmony'
$product.compatibleSdkVersion = '26.0.0'
$product | Add-Member NoteProperty compileSdkVersion '26.0.0'
$profile | ConvertTo-Json -Depth 30 | Set-Content -LiteralPath $profilePath -Encoding utf8

$appPath = Join-Path $probe 'AppScope/app.json5'
$app = Get-Content -Raw -LiteralPath $appPath | ConvertFrom-Json
$app.app.bundleName = 'com.wenfolio.d2nativeprobe'
$app | ConvertTo-Json -Depth 30 | Set-Content -LiteralPath $appPath -Encoding utf8

foreach ($module in @('example/entry', 'd2')) {
  $modulePath = Join-Path $sourceTree "$module/src/main/module.json5"
  $profile = Get-Content -Raw -LiteralPath $modulePath | ConvertFrom-Json
  $profile.module.deviceTypes = @('default')
  $profile | ConvertTo-Json -Depth 30 | Set-Content -LiteralPath $modulePath -Encoding utf8
}

if (-not $env:OHOS_BASE_SDK_HOME -and $env:DEVECO_HOME) {
  $bundledSdk = Join-Path $env:DEVECO_HOME 'sdk/default/openharmony'
  $manifest = Join-Path $bundledSdk 'ets/oh-uni-package.json'
  if ((Test-Path -LiteralPath $manifest) -and
      (Get-Content -Raw -LiteralPath $manifest | ConvertFrom-Json).platformVersion -eq '26.0.0') {
    $sdkHome = (New-Item -ItemType Directory -Path (Join-Path $root '.build-cache/openharmony-sdk') -Force).FullName
    $sdkVersion = Join-Path $sdkHome '26.0.0'
    if (-not (Test-Path -LiteralPath $sdkVersion)) {
      New-Item -ItemType Junction -Path $sdkVersion -Target $bundledSdk | Out-Null
    }
    "sdk.dir=$($sdkHome.Replace('\', '/'))" | Set-Content -LiteralPath (Join-Path $probe 'local.properties') -Encoding utf8
  }
}

$probe
