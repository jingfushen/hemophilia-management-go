[CmdletBinding()]
param(
    [Parameter()]
    [string]$FlutterExecutable = 'flutter',

    [Parameter()]
    [switch]$SkipTests
)

$ErrorActionPreference = 'Stop'

function Get-AbsolutePath {
    param(
        [Parameter(Mandatory)]
        [string]$Path
    )

    return [System.IO.Path]::GetFullPath($Path)
}

function Test-SamePath {
    param(
        [Parameter(Mandatory)]
        [string]$Left,

        [Parameter(Mandatory)]
        [string]$Right
    )

    $leftAbsolute = Get-AbsolutePath -Path $Left
    $rightAbsolute = Get-AbsolutePath -Path $Right
    return [System.StringComparer]::OrdinalIgnoreCase.Equals($leftAbsolute, $rightAbsolute)
}

function Assert-FlutterPublishTarget {
    param(
        [Parameter(Mandatory)]
        [string]$Candidate,

        [Parameter(Mandatory)]
        [string]$ProjectRoot
    )

    $expected = Get-AbsolutePath -Path (Join-Path $ProjectRoot 'flutter_web')
    if (Test-Path -LiteralPath $Candidate) {
        $resolvedCandidate = (Resolve-Path -LiteralPath $Candidate).Path
    }
    else {
        $resolvedCandidate = Get-AbsolutePath -Path $Candidate
    }

    if (-not (Test-SamePath -Left $resolvedCandidate -Right $expected)) {
        throw "发布目标不安全：解析后的路径必须恰为项目根下 flutter_web：$expected；实际为 $resolvedCandidate"
    }

    if (Test-Path -LiteralPath $resolvedCandidate) {
        $targetItem = Get-Item -LiteralPath $resolvedCandidate -Force
        if (-not $targetItem.PSIsContainer) {
            throw "发布目标不是目录：$resolvedCandidate"
        }
        if (($targetItem.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
            throw "发布目标不能是符号链接或其他 reparse point：$resolvedCandidate"
        }
    }

    return $expected
}

function Invoke-FlutterStage {
    param(
        [Parameter(Mandatory)]
        [string]$Stage,

        [Parameter(Mandatory)]
        [string[]]$Arguments
    )

    Write-Host "【$Stage】运行：$FlutterExecutable $($Arguments -join ' ')"
    & $FlutterExecutable @Arguments
    $exitCode = $LASTEXITCODE
    if ($exitCode -ne 0) {
        throw "Flutter 阶段 '$Stage' 失败，退出码：$exitCode"
    }
}

function Assert-LocalWebResources {
    param(
        [Parameter(Mandatory)]
        [string]$BuildOutput
    )

    $bootstrapPath = Join-Path $BuildOutput 'flutter_bootstrap.js'
    if (-not (Test-Path -LiteralPath $bootstrapPath -PathType Leaf)) {
        throw "Flutter release 缺少 flutter_bootstrap.js：$bootstrapPath"
    }

    $bootstrap = Get-Content -LiteralPath $bootstrapPath -Raw
    $configMatch = [System.Text.RegularExpressions.Regex]::Match(
        $bootstrap,
        '(?s)_flutter\.buildConfig\s*=\s*(\{.*?\});'
    )
    if (-not $configMatch.Success) {
        throw 'Flutter release 缺少可解析的本地 Web buildConfig。'
    }
    $buildConfig = $configMatch.Groups[1].Value | ConvertFrom-Json
    if ($buildConfig.useLocalCanvasKit -ne $true) {
        throw 'Flutter release 未启用 useLocalCanvasKit=true，拒绝发布外部 CanvasKit CDN 配置。'
    }

    $requiredLocalResources = @(
        'canvaskit\canvaskit.js',
        'canvaskit\canvaskit.wasm',
        'assets\fonts\fallback\Roboto-Regular.ttf'
    )
    foreach ($relativePath in $requiredLocalResources) {
        $resourcePath = Join-Path $BuildOutput $relativePath
        if (-not (Test-Path -LiteralPath $resourcePath -PathType Leaf)) {
            throw "Flutter release 缺少同源 Web runtime 资源：$resourcePath"
        }
    }

    $notoPath = Join-Path $BuildOutput 'assets\assets\fonts\NotoSansCJKsc-Regular.otf'
    if (-not (Test-Path -LiteralPath $notoPath -PathType Leaf)) {
        throw "Flutter release 缺少本地 Noto CJK 字体：$notoPath"
    }
    $notoItem = Get-Item -LiteralPath $notoPath -Force
    $expectedNotoLength = 16437364
    if ($notoItem.Length -ne $expectedNotoLength) {
        throw "Noto CJK 字体大小不匹配：期望 $expectedNotoLength，实际 $($notoItem.Length)"
    }
    $expectedNotoHash = '2C76254F6FC379FDDFCE0A7E84FB5385BB135D3E399294F6EEB6680D0365B74B'
    $actualNotoHash = (Get-FileHash -LiteralPath $notoPath -Algorithm SHA256).Hash
    if (-not [System.StringComparer]::OrdinalIgnoreCase.Equals($actualNotoHash, $expectedNotoHash)) {
        throw "Noto CJK 字体 SHA-256 不匹配：期望 $expectedNotoHash，实际 $actualNotoHash"
    }
    Write-Host '【资源】已确认 CanvasKit、Roboto 与 Noto CJK 位于 release bundle，未使用外部 CDN。'
}

function Remove-PublicDebugFiles {
    param(
        [Parameter(Mandatory)]
        [string]$PublishTarget,

        [Parameter(Mandatory)]
        [string]$ProjectRoot
    )

    # Re-validate immediately before scanning/removing anything from the
    # published tree. No broad path or environment variable is accepted here.
    $safeTarget = Assert-FlutterPublishTarget -Candidate $PublishTarget -ProjectRoot $ProjectRoot
    $targetPrefix = $safeTarget.TrimEnd('\', '/') + [System.IO.Path]::DirectorySeparatorChar
    $debugFiles = @(
        Get-ChildItem -LiteralPath $safeTarget -Recurse -File -Force |
            Where-Object {
                $name = $_.Name.ToLowerInvariant()
                $name -eq 'symbols' -or $name.EndsWith('.map') -or $name.EndsWith('.symbols')
            }
    )

    foreach ($debugFile in $debugFiles) {
        $resolvedFile = Get-AbsolutePath -Path $debugFile.FullName
        if (-not $resolvedFile.StartsWith($targetPrefix, [System.StringComparison]::OrdinalIgnoreCase)) {
            throw "拒绝清理发布目录外的文件：$resolvedFile"
        }
        Write-Host "【发布】移除不公开的调试产物：$resolvedFile"
        Remove-Item -LiteralPath $resolvedFile -Force
    }

    $debugDirectories = @(
        Get-ChildItem -LiteralPath $safeTarget -Recurse -Directory -Force |
            Where-Object { $_.Name -ieq 'symbols' }
    )
    if ($debugDirectories.Count -gt 0) {
        $paths = $debugDirectories.FullName -join ', '
        throw "发布目录仍包含不应公开的 symbols 目录：$paths"
    }

    $remainingDebugFiles = @(
        Get-ChildItem -LiteralPath $safeTarget -Recurse -File -Force |
            Where-Object {
                $name = $_.Name.ToLowerInvariant()
                $name -eq 'symbols' -or $name.EndsWith('.map') -or $name.EndsWith('.symbols')
            }
    )
    if ($remainingDebugFiles.Count -gt 0) {
        throw '发布目录仍包含 maps/symbols 调试产物，拒绝完成发布。'
    }
}

$scriptRoot = (Resolve-Path -LiteralPath $PSScriptRoot).Path
$projectRoot = Get-AbsolutePath -Path (Join-Path $scriptRoot '..')
$flutterRoot = Get-AbsolutePath -Path (Join-Path $projectRoot 'flutter_app')
$publishCandidate = Get-AbsolutePath -Path (Join-Path $projectRoot 'flutter_web')

if (-not (Test-Path -LiteralPath (Join-Path $projectRoot 'go.mod') -PathType Leaf)) {
    throw "项目根校验失败：未找到 $projectRoot\go.mod"
}
if (-not (Test-Path -LiteralPath (Join-Path $flutterRoot 'pubspec.yaml') -PathType Leaf)) {
    throw "Flutter 工程校验失败：未找到 $flutterRoot\pubspec.yaml"
}

# Validate the exact destination before any build or recursive synchronization.
$publishTarget = Assert-FlutterPublishTarget -Candidate $publishCandidate -ProjectRoot $projectRoot
$locationPushed = $false

try {
    Push-Location -LiteralPath $flutterRoot
    $locationPushed = $true

    Invoke-FlutterStage -Stage '依赖' -Arguments @('pub', 'get')
    Invoke-FlutterStage -Stage '静态分析' -Arguments @('analyze')
    if ($SkipTests) {
        Write-Host '【测试】已按参数跳过 flutter test'
    }
    else {
        Invoke-FlutterStage -Stage '测试' -Arguments @('test')
    }
    Invoke-FlutterStage -Stage 'Web 发布构建' -Arguments @(
        'build', 'web', '--release',
        '--base-href', '/flutter_web/',
        '--no-wasm-dry-run',
        '--no-web-resources-cdn'
    )

    $buildWeb = Get-AbsolutePath -Path (Join-Path $flutterRoot 'build\web')
    if (-not (Test-Path -LiteralPath $buildWeb -PathType Container)) {
        throw "Flutter 构建完成但未找到默认产物目录：$buildWeb"
    }
    Assert-LocalWebResources -BuildOutput $buildWeb
    if (Test-SamePath -Left $buildWeb -Right $publishTarget) {
        throw '拒绝发布：默认 build/web 不得与根 flutter_web 使用同一路径。'
    }

    Write-Host "【发布】同步默认产物 $buildWeb 到 $publishTarget"
    if (-not (Test-Path -LiteralPath $publishTarget)) {
        New-Item -ItemType Directory -Path $publishTarget -Force | Out-Null
    }
    # Re-validate immediately before /MIR. The command can purge stale files,
    # so its destination must remain exactly the project-root flutter_web tree.
    $publishTarget = Assert-FlutterPublishTarget -Candidate $publishTarget -ProjectRoot $projectRoot
    $robocopyCommand = Get-Command robocopy.exe -ErrorAction SilentlyContinue
    if (-not $robocopyCommand) {
        throw '发布需要 Windows robocopy.exe，但当前环境未找到该命令。'
    }

    & $robocopyCommand.Source $buildWeb $publishTarget `
        '/MIR' '/R:2' '/W:1' '/XJ' '/COPY:DAT' '/DCOPY:DAT' `
        '/XF' '*.map' '*.symbols' '/XD' 'symbols' '/NFL' '/NDL' '/NP'
    $copyExitCode = $LASTEXITCODE
    if ($copyExitCode -ge 8) {
        throw "Flutter 发布目录同步失败，robocopy 退出码：$copyExitCode"
    }

    Remove-PublicDebugFiles -PublishTarget $publishTarget -ProjectRoot $projectRoot
    Write-Host '【完成】Flutter Web 已发布到根目录 flutter_web；maps/symbols 未公开。'
}
finally {
    if ($locationPushed) {
        Pop-Location
    }
}
