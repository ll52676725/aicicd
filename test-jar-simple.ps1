# Jar包部署API简单测试脚本

$baseUrl = "http://localhost:8081/api/v1"
$token = $null

Write-Host "=== Jar包部署API测试 ===" -ForegroundColor Cyan
Write-Host ""

# 1. 登录
Write-Host "[1] 登录..." -ForegroundColor Yellow
$loginBody = '{"username":"admin","password":"admin123"}'
$loginResponse = Invoke-RestMethod -Uri "$baseUrl/auth/login" -Method POST -Body $loginBody -ContentType "application/json"
if ($loginResponse.code -eq 0) {
    $token = $loginResponse.data.token
    Write-Host "OK - 登录成功" -ForegroundColor Green
} else {
    Write-Host "FAIL - 登录失败: $($loginResponse.message)" -ForegroundColor Red
    exit
}
$headers = @{ "Authorization" = "Bearer $token" }
Write-Host ""

# 2. 获取部署列表
Write-Host "[2] 获取部署列表..." -ForegroundColor Yellow
$listResponse = Invoke-RestMethod -Uri "$baseUrl/jars?page=1&size=10" -Method GET -Headers $headers
if ($listResponse.code -eq 0) {
    Write-Host "OK - 共 $($listResponse.total) 条记录" -ForegroundColor Green
} else {
    Write-Host "FAIL - 获取列表失败: $($listResponse.message)" -ForegroundColor Red
}
Write-Host ""

# 3. 检查是否有测试Jar包，没有则创建
$testJar = "test-app.jar"
if (-not (Test-Path $testJar)) {
    Write-Host "[3] 创建测试Jar包..." -ForegroundColor Yellow
    & java -version 2>&1 | Out-Null
    if ($LASTEXITCODE -eq 0) {
        $tempDir = "temp-jar-build"
        New-Item -ItemType Directory -Path $tempDir -Force | Out-Null
        New-Item -ItemType Directory -Path "$tempDir/META-INF" -Force | Out-Null

        # 创建Manifest
        "Manifest-Version: 1.0" | Out-File -FilePath "$tempDir/META-INF/MANIFEST.MF" -Encoding ASCII
        "Main-Class: Test" | Out-File -FilePath "$tempDir/META-INF/MANIFEST.MF" -Append -Encoding ASCII

        # 创建Java类
        @"
public class Test {
    public static void main(String[] args) throws Exception {
        System.out.println("Test app started!");
        String port = System.getProperty("server.port", "8080");
        System.out.println("Port: " + port);
        String profile = System.getProperty("spring.profiles.active", "default");
        System.out.println("Profile: " + profile);
        for (int i = 0; i < 10; i++) {
            Thread.sleep(1000);
            System.out.println("Running... " + i);
        }
    }
}
"@ | Out-File -FilePath "$tempDir/Test.java" -Encoding ASCII

        # 编译和打包
        Push-Location $tempDir
        & javac Test.java
        & jar cvf "../$testJar" .
        Pop-Location
        Remove-Item -Path $tempDir -Recurse -Force

        if (Test-Path $testJar) {
            $size = (Get-Item $testJar).Length
            Write-Host "OK - 测试Jar包已创建: $size bytes" -ForegroundColor Green
        } else {
            Write-Host "FAIL - 无法创建测试Jar包" -ForegroundColor Red
            exit
        }
    } else {
        Write-Host "FAIL - 未检测到Java环境，请先安装JDK" -ForegroundColor Red
        exit
    }
} else {
    Write-Host "[3] 测试Jar包已存在" -ForegroundColor Yellow
}
Write-Host ""

# 4. 上传Jar包
Write-Host "[4] 上传Jar包..." -ForegroundColor Yellow
$fileBytes = [System.IO.File]::ReadAllBytes($testJar)
$fileEnc = [System.Text.Encoding]::GetEncoding('ISO-8859-1').GetString($fileBytes)
$boundary = [System.Guid]::NewGuid().ToString()
$LF = "`r`n"

$bodyLines = @(
    "--$boundary",
    "Content-Disposition: form-data; name=`"app_name`"",
    "",
    "test-app",
    "--$boundary",
    "Content-Disposition: form-data; name=`"port`"",
    "",
    "8090",
    "--$boundary",
    "Content-Disposition: form-data; name=`"jvm_options`"",
    "",
    "-Xmx256m",
    "--$boundary",
    "Content-Disposition: form-data; name=`"file`"; filename=`"$testJar`"",
    "Content-Type: application/java-archive",
    "",
    $fileEnc,
    "--$boundary--",
    ""
)
$body = $bodyLines -join $LF

try {
    $uploadResponse = Invoke-RestMethod -Uri "$baseUrl/jars/upload" -Method POST -Body $body `
        -ContentType "multipart/form-data; boundary=`"$boundary`"" -Headers $headers
    if ($uploadResponse.code -eq 0) {
        $deployId = $uploadResponse.data.id
        Write-Host "OK - 上传成功, ID: $deployId" -ForegroundColor Green
        Write-Host "  应用: $($uploadResponse.data.app_name)" -ForegroundColor Gray
        Write-Host "  状态: $($uploadResponse.data.status)" -ForegroundColor Gray
        Write-Host "  文件: $($uploadResponse.data.file_name)" -ForegroundColor Gray
    } else {
        Write-Host "FAIL - 上传失败: $($uploadResponse.message)" -ForegroundColor Red
        exit
    }
} catch {
    Write-Host "FAIL - 上传异常: $($_.Exception.Message)" -ForegroundColor Red
    exit
}
Write-Host ""

# 5. 启动Jar包
Write-Host "[5] 启动Jar包..." -ForegroundColor Yellow
$startBody = "{}"
try {
    $startResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/start" -Method POST -Body $startBody `
        -ContentType "application/json" -Headers $headers
    if ($startResponse.code -eq 0) {
        Write-Host "OK - 启动命令已执行" -ForegroundColor Green
        Write-Host "  PID: $($startResponse.data.pid)" -ForegroundColor Gray
        Write-Host "  端口: $($startResponse.data.port)" -ForegroundColor Gray
        Write-Host "  状态: $($startResponse.data.status)" -ForegroundColor Gray
        Write-Host ""
        Write-Host "等待3秒..." -ForegroundColor Cyan
        Start-Sleep -Seconds 3
    } else {
        Write-Host "FAIL - 启动失败: $($startResponse.message)" -ForegroundColor Red
    }
} catch {
    Write-Host "FAIL - 启动异常: $($_.Exception.Message)" -ForegroundColor Red
}
Write-Host ""

# 6. 获取状态
Write-Host "[6] 获取应用状态..." -ForegroundColor Yellow
try {
    $statusResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId" -Method GET -Headers $headers
    if ($statusResponse.code -eq 0) {
        Write-Host "OK - 当前状态: $($statusResponse.data.status)" -ForegroundColor Green
        Write-Host "  PID: $($statusResponse.data.pid)" -ForegroundColor Gray
        Write-Host "  启动时间: $($statusResponse.data.started_at)" -ForegroundColor Gray
    }
} catch {
    Write-Host "FAIL - 获取状态异常: $($_.Exception.Message)" -ForegroundColor Red
}
Write-Host ""

# 7. 获取日志
Write-Host "[7] 获取运行日志..." -ForegroundColor Yellow
try {
    $logsResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/logs?tail=30" -Method GET -Headers $headers
    if ($logsResponse.code -eq 0) {
        Write-Host "OK - 共 $($logsResponse.data.Count) 条日志" -ForegroundColor Green
        foreach ($log in $logsResponse.data) {
            Write-Host "  [$($log.log_type)] $($log.content)" -ForegroundColor Gray
        }
    }
} catch {
    Write-Host "FAIL - 获取日志异常: $($_.Exception.Message)" -ForegroundColor Red
}
Write-Host ""

# 8. 停止应用
Write-Host "[8] 停止应用..." -ForegroundColor Yellow
try {
    $stopResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/stop" -Method POST -Headers $headers
    if ($stopResponse.code -eq 0) {
        Write-Host "OK - 已停止, 状态: $($stopResponse.data.status)" -ForegroundColor Green
    }
} catch {
    Write-Host "FAIL - 停止异常: $($_.Exception.Message)" -ForegroundColor Red
}
Write-Host ""

# 9. 删除部署
Write-Host "[9] 删除部署..." -ForegroundColor Yellow
try {
    $deleteResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId" -Method DELETE -Headers $headers
    if ($deleteResponse.code -eq 0) {
        Write-Host "OK - 已删除" -ForegroundColor Green
    }
} catch {
    Write-Host "FAIL - 删除异常: $($_.Exception.Message)" -ForegroundColor Red
}
Write-Host ""

# 清理
if (Test-Path $testJar) {
    Remove-Item -Path $testJar -Force
}

Write-Host "=== 测试完成 ===" -ForegroundColor Cyan
Write-Host ""
Write-Host "API列表:" -ForegroundColor Yellow
Write-Host "  POST   /api/v1/jars/upload          - 上传Jar包" -ForegroundColor Gray
Write-Host "  GET    /api/v1/jars                 - 部署列表" -ForegroundColor Gray
Write-Host "  GET    /api/v1/jars/:id             - 部署详情" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/start       - 启动应用" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/stop        - 停止应用" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/restart     - 重启应用" -ForegroundColor Gray
Write-Host "  GET    /api/v1/jars/:id/logs        - 运行日志" -ForegroundColor Gray
Write-Host "  DELETE /api/v1/jars/:id             - 删除部署" -ForegroundColor Gray
