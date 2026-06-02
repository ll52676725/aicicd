# Jar包部署API测试脚本
# 测试完整的Jar包上传 -> 启动 -> 状态检查 -> 停止 -> 删除闭环

$baseUrl = "http://localhost:8081/api/v1"
$token = $null
$deployId = $null

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Jar包部署API测试脚本" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# ==================== 1. 登录 ====================
Write-Host "[1/8] 用户登录..." -ForegroundColor Yellow
$loginBody = @{
    username = "admin"
    password = "admin123"
} | ConvertTo-Json

try {
    $loginResponse = Invoke-RestMethod -Uri "$baseUrl/auth/login" -Method POST -Body $loginBody -ContentType "application/json"
    if ($loginResponse.code -eq 0 -and $loginResponse.data -and $loginResponse.data.token) {
        $token = $loginResponse.data.token
        Write-Host "✅ 登录成功，获取到Token" -ForegroundColor Green
    } else {
        Write-Host "❌ 登录失败: $($loginResponse.message)" -ForegroundColor Red
        exit 1
    }
} catch {
    Write-Host "❌ 登录异常: $($_.Exception.Message)" -ForegroundColor Red
    exit 1
}

# 配置请求头
$headers = @{
    "Authorization" = "Bearer $token"
}
Write-Host ""

# ==================== 2. 创建测试Jar包 ====================
Write-Host "[2/8] 创建测试Jar包..." -ForegroundColor Yellow
$testJarPath = "test-app.jar"

# 检查是否有Java环境
try {
    $javaVersion = & java -version 2>&1
    Write-Host "✅ 检测到Java环境: $javaVersion" -ForegroundColor Green

    # 创建一个简单的可执行Jar包（使用Spring Boot方式）
    # 这里创建一个空的jar文件作为测试
    if (-not (Test-Path $testJarPath)) {
        # 创建一个临时目录结构
        $tempDir = "temp-jar"
        New-Item -ItemType Directory -Path $tempDir -Force | Out-Null

        # 创建MANIFEST.MF
        $manifestDir = Join-Path $tempDir "META-INF"
        New-Item -ItemType Directory -Path $manifestDir -Force | Out-Null
        "Manifest-Version: 1.0`nMain-Class: Test`n" | Out-File -FilePath (Join-Path $manifestDir "MANIFEST.MF") -Encoding ASCII

        # 创建测试类（简单的循环输出）
        $testClass = @"
public class Test {
    public static void main(String[] args) throws Exception {
        System.out.println("测试应用启动成功！");
        System.out.println("参数: " + java.util.Arrays.toString(args));
        int port = 8080;
        try {
            port = Integer.parseInt(System.getProperty("server.port", "8080"));
        } catch (Exception e) {}
        System.out.println("服务端口: " + port);
        String profile = System.getProperty("spring.profiles.active", "default");
        System.out.println("环境: " + profile);
        // 保持运行
        while (true) {
            Thread.sleep(1000);
            System.out.println("应用运行中... " + new java.util.Date());
        }
    }
}
"@
        $testClass | Out-File -FilePath (Join-Path $tempDir "Test.java") -Encoding ASCII

        # 编译Java类
        Push-Location $tempDir
        & javac Test.java 2>&1
        Pop-Location

        # 打包成jar
        & jar cvf $testJarPath -C $tempDir . 2>&1 | Out-Null

        # 清理临时文件
        Remove-Item -Path $tempDir -Recurse -Force

        if (Test-Path $testJarPath) {
            $jarSize = (Get-Item $testJarPath).Length
            Write-Host "✅ 测试Jar包创建成功: $testJarPath ($jarSize bytes)" -ForegroundColor Green
        } else {
            Write-Host "⚠️  测试Jar包创建失败，使用现有Jar包或手动上传" -ForegroundColor Yellow
        }
    } else {
        Write-Host "✅ 测试Jar包已存在: $testJarPath" -ForegroundColor Green
    }
} catch {
    Write-Host "⚠️  Java环境检测失败: $($_.Exception.Message)" -ForegroundColor Yellow
    Write-Host "⚠️  请确保已安装JDK并配置环境变量" -ForegroundColor Yellow
    Write-Host "⚠️  将跳过自动创建测试Jar包，使用手动上传方式" -ForegroundColor Yellow
}
Write-Host ""

# ==================== 3. 上传Jar包 ====================
Write-Host "[3/8] 上传Jar包..." -ForegroundColor Yellow

if (Test-Path $testJarPath) {
    $fileBytes = [System.IO.File]::ReadAllBytes($testJarPath)
    $fileEnc = [System.Text.Encoding]::GetEncoding('ISO-8859-1').GetString($fileBytes)
    $boundary = [System.Guid]::NewGuid().ToString()
    $LF = "`r`n"

    $bodyLines = @(
        "--$boundary",
        "Content-Disposition: form-data; name=`"app_name`"",
        "",
        "test-application",
        "--$boundary",
        "Content-Disposition: form-data; name=`"port`"",
        "",
        "8090",
        "--$boundary",
        "Content-Disposition: form-data; name=`"jvm_options`"",
        "",
        "-Xmx256m -Xms128m",
        "--$boundary",
        "Content-Disposition: form-data; name=`"profile`"",
        "",
        "dev",
        "--$boundary",
        "Content-Disposition: form-data; name=`"remark`"",
        "",
        "API测试上传",
        "--$boundary",
        "Content-Disposition: form-data; name=`"file`"; filename=`"$testJarPath`"",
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

        if ($uploadResponse.code -eq 0 -and $uploadResponse.data) {
            $deployId = $uploadResponse.data.id
            Write-Host "✅ Jar包上传成功" -ForegroundColor Green
            Write-Host "  部署ID: $($uploadResponse.data.id)" -ForegroundColor Gray
            Write-Host "  应用名称: $($uploadResponse.data.app_name)" -ForegroundColor Gray
            Write-Host "  文件名称: $($uploadResponse.data.file_name)" -ForegroundColor Gray
            Write-Host "  文件大小: $($uploadResponse.data.file_size) bytes" -ForegroundColor Gray
            Write-Host "  文件哈希: $($uploadResponse.data.file_hash)" -ForegroundColor Gray
            Write-Host "  状态: $($uploadResponse.data.status)" -ForegroundColor Gray
        } else {
            Write-Host "❌ Jar包上传失败: $($uploadResponse.message)" -ForegroundColor Red
            exit 1
        }
    } catch {
        Write-Host "❌ Jar包上传异常: $($_.Exception.Message)" -ForegroundColor Red
        if ($_.Exception.Response) {
            $reader = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream())
            $responseBody = $reader.ReadToEnd()
            Write-Host "响应内容: $responseBody" -ForegroundColor Red
        }
        exit 1
    }
} else {
    Write-Host "⚠️  测试Jar包不存在，跳过上传测试" -ForegroundColor Yellow
    Write-Host "请手动执行以下步骤测试：" -ForegroundColor Yellow
    Write-Host "  1. 准备一个可执行的Jar包" -ForegroundColor Yellow
    Write-Host "  2. 使用curl或Postman上传到: POST $baseUrl/jars/upload" -ForegroundColor Yellow
    exit 0
}
Write-Host ""

# ==================== 4. 获取部署列表 ====================
Write-Host "[4/8] 获取部署列表..." -ForegroundColor Yellow
try {
    $listResponse = Invoke-RestMethod -Uri "$baseUrl/jars?page=1&size=10" -Method GET -Headers $headers
    if ($listResponse.code -eq 0) {
        Write-Host "✅ 获取部署列表成功，共 $($listResponse.total) 条记录" -ForegroundColor Green
        foreach ($item in $listResponse.data) {
            Write-Host "  ID: $($item.id), 应用: $($item.app_name), 状态: $($item.status)" -ForegroundColor Gray
        }
    } else {
        Write-Host "❌ 获取部署列表失败: $($listResponse.message)" -ForegroundColor Red
    }
} catch {
    Write-Host "❌ 获取部署列表异常: $($_.Exception.Message)" -ForegroundColor Red
}
Write-Host ""

# ==================== 5. 启动Jar包 ====================
Write-Host "[5/8] 启动Jar包应用..." -ForegroundColor Yellow
if ($deployId) {
    $startBody = @{} | ConvertTo-Json
    try {
        $startResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/start" -Method POST `
            -Body $startBody -ContentType "application/json" -Headers $headers

        if ($startResponse.code -eq 0 -and $startResponse.data) {
            Write-Host "✅ Jar包启动命令已执行" -ForegroundColor Green
            Write-Host "  进程ID: $($startResponse.data.pid)" -ForegroundColor Gray
            Write-Host "  端口: $($startResponse.data.port)" -ForegroundColor Gray
            Write-Host "  状态: $($startResponse.data.status)" -ForegroundColor Gray
            Write-Host ""
            Write-Host "⏳ 等待应用启动（5秒）..." -ForegroundColor Cyan
            Start-Sleep -Seconds 5
        } else {
            Write-Host "❌ Jar包启动失败: $($startResponse.message)" -ForegroundColor Red
        }
    } catch {
        Write-Host "❌ Jar包启动异常: $($_.Exception.Message)" -ForegroundColor Red
        if ($_.Exception.Response) {
            $reader = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream())
            $responseBody = $reader.ReadToEnd()
            Write-Host "响应内容: $responseBody" -ForegroundColor Red
        }
    }
}
Write-Host ""

# ==================== 6. 获取应用状态和日志 ====================
Write-Host "[6/8] 获取应用状态和日志..." -ForegroundColor Yellow
if ($deployId) {
    try {
        $statusResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId" -Method GET -Headers $headers
        if ($statusResponse.code -eq 0 -and $statusResponse.data) {
            Write-Host "✅ 获取应用状态成功" -ForegroundColor Green
            Write-Host "  应用名称: $($statusResponse.data.app_name)" -ForegroundColor Gray
            Write-Host "  进程ID: $($statusResponse.data.pid)" -ForegroundColor Gray
            Write-Host "  运行状态: $($statusResponse.data.status)" -ForegroundColor Gray
            Write-Host "  启动时间: $($statusResponse.data.started_at)" -ForegroundColor Gray
        }
    } catch {
        Write-Host "❌ 获取应用状态异常: $($_.Exception.Message)" -ForegroundColor Red
    }

    Write-Host ""
    Write-Host "获取运行日志（最近50行）:" -ForegroundColor Cyan
    try {
        $logsResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/logs?tail=50" -Method GET -Headers $headers
        if ($logsResponse.code -eq 0 -and $logsResponse.data) {
            Write-Host "✅ 获取日志成功，共 $($logsResponse.data.Count) 条" -ForegroundColor Green
            foreach ($log in $logsResponse.data) {
                $time = $log.created_at
                $type = $log.log_type.PadRight(7)
                Write-Host "  [$time] [$type] $($log.content)" -ForegroundColor Gray
            }
        }
    } catch {
        Write-Host "❌ 获取日志异常: $($_.Exception.Message)" -ForegroundColor Red
    }
}
Write-Host ""

# ==================== 7. 健康检查 ====================
Write-Host "[7/8] 执行健康检查..." -ForegroundColor Yellow
if ($deployId) {
    try {
        $healthResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/health-check" -Method POST -Headers $headers
        if ($healthResponse.code -eq 0 -and $healthResponse.data) {
            $healthy = $healthResponse.data.healthy
            $message = $healthResponse.data.message
            if ($healthy) {
                Write-Host "✅ 健康检查通过: $message" -ForegroundColor Green
            } else {
                Write-Host "⚠️  健康检查未通过（正常，测试应用可能没有健康检查端点）: $message" -ForegroundColor Yellow
            }
        }
    } catch {
        Write-Host "⚠️  健康检查异常（正常，测试应用可能没有健康检查端点）: $($_.Exception.Message)" -ForegroundColor Yellow
    }
}
Write-Host ""

# ==================== 8. 停止并删除 ====================
Write-Host "[8/8] 停止并删除应用..." -ForegroundColor Yellow
if ($deployId) {
    # 先停止
    try {
        $stopResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId/stop" -Method POST -Headers $headers
        if ($stopResponse.code -eq 0 -and $stopResponse.data) {
            Write-Host "✅ 应用已停止，状态: $($stopResponse.data.status)" -ForegroundColor Green
        } else {
            Write-Host "❌ 停止应用失败: $($stopResponse.message)" -ForegroundColor Red
        }
    } catch {
        Write-Host "❌ 停止应用异常: $($_.Exception.Message)" -ForegroundColor Red
    }

    Write-Host ""
    Write-Host "删除部署记录..." -ForegroundColor Cyan
    try {
        $deleteResponse = Invoke-RestMethod -Uri "$baseUrl/jars/$deployId" -Method DELETE -Headers $headers
        if ($deleteResponse.code -eq 0) {
            Write-Host "✅ 部署记录已删除" -ForegroundColor Green
        } else {
            Write-Host "❌ 删除部署记录失败: $($deleteResponse.message)" -ForegroundColor Red
        }
    } catch {
        Write-Host "❌ 删除部署记录异常: $($_.Exception.Message)" -ForegroundColor Red
    }
}
Write-Host ""

# ==================== 测试完成 ====================
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  测试完成！" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""
Write-Host "API接口列表:" -ForegroundColor Yellow
Write-Host "  POST   /api/v1/jars/upload          - 上传Jar包" -ForegroundColor Gray
Write-Host "  GET    /api/v1/jars                 - 获取部署列表" -ForegroundColor Gray
Write-Host "  GET    /api/v1/jars/:id             - 获取部署详情" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/start       - 启动应用" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/stop        - 停止应用" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/restart     - 重启应用" -ForegroundColor Gray
Write-Host "  POST   /api/v1/jars/:id/health-check - 健康检查" -ForegroundColor Gray
Write-Host "  GET    /api/v1/jars/:id/logs        - 获取运行日志" -ForegroundColor Gray
Write-Host "  DELETE /api/v1/jars/:id             - 删除部署" -ForegroundColor Gray
Write-Host ""
Write-Host "上传请求参数 (multipart/form-data):" -ForegroundColor Yellow
Write-Host "  file        - Jar包文件 (必填)" -ForegroundColor Gray
Write-Host "  app_name    - 应用名称 (必填)" -ForegroundColor Gray
Write-Host "  port        - 应用端口 (可选)" -ForegroundColor Gray
Write-Host "  jvm_options - JVM参数 (可选，如 -Xmx512m)" -ForegroundColor Gray
Write-Host "  program_args - 程序参数 (可选)" -ForegroundColor Gray
Write-Host "  profile     - Spring Profile (可选，如 dev)" -ForegroundColor Gray
Write-Host "  project_id  - 关联项目ID (可选)" -ForegroundColor Gray
Write-Host "  remark      - 备注 (可选)" -ForegroundColor Gray
Write-Host ""

# 清理测试文件
if (Test-Path $testJarPath) {
    Remove-Item -Path $testJarPath -Force
    Write-Host "🧹 测试文件已清理" -ForegroundColor Gray
}
