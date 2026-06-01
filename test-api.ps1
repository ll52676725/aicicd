# CI/CD 服务 API 自动化测试脚本
$baseUrl = "http://localhost:8080/api/v1"
$token = $null

# 公用请求头（登录后）
function Get-Headers {
    if ($token) {
        return @{ "Authorization" = "Bearer $token" }
    }
    return @{}
}

# 通用 POST 请求
function Post($path, $body) {
    $headers = Get-Headers
    try {
        $res = Invoke-RestMethod -Uri "$baseUrl$path" -Method POST `
            -Headers $headers -ContentType "application/json" `
            -Body ($body | ConvertTo-Json -Depth 10) -ErrorAction Stop
        return $res
    } catch {
        Write-Host "  ❌ 请求失败: $path" -ForegroundColor Red
        if ($_.Exception.Response) {
            $reader = [System.IO.StreamReader]::new($_.Exception.Response.GetResponseStream())
            $errBody = $reader.ReadToEnd()
            Write-Host "     $errBody" -ForegroundColor DarkRed
        } else {
            Write-Host "     $_" -ForegroundColor DarkRed
        }
        return $null
    }
}

# 通用 GET 请求
function Get($path) {
    $headers = Get-Headers
    try {
        $res = Invoke-RestMethod -Uri "$baseUrl$path" -Method GET -Headers $headers -ErrorAction Stop
        return $res
    } catch {
        Write-Host "  ❌ 请求失败: $path" -ForegroundColor Red
        return $null
    }
}

# 通用 DELETE 请求
function Delete($path) {
    $headers = Get-Headers
    try {
        $res = Invoke-RestMethod -Uri "$baseUrl$path" -Method DELETE -Headers $headers -ErrorAction Stop
        return $res
    } catch {
        Write-Host "  ❌ 请求失败: $path" -ForegroundColor Red
        return $null
    }
}

Write-Host "`n======================================" -ForegroundColor Cyan
Write-Host "  CI/CD API 自动化测试" -ForegroundColor Cyan
Write-Host "======================================`n" -ForegroundColor Cyan

# ======================================
# 1. 登录测试
# ======================================
Write-Host "[1/8] 登录测试" -ForegroundColor Yellow
$loginBody = @{ username = "admin"; password = "admin123" }
$res = Post "/auth/login" $loginBody
if ($res -and $res.data.token) {
    $token = $res.data.token
    Write-Host "  ✅ 登录成功，获取 Token" -ForegroundColor Green
} else {
    Write-Host "  ❌ 登录失败" -ForegroundColor Red
    exit 1
}

# ======================================
# 2. 仪表盘统计测试
# ======================================
Write-Host "[2/8] 仪表盘统计测试" -ForegroundColor Yellow
$res = Get "/dashboard/stats"
if ($res -and $res.data) {
    $stats = $res.data
    Write-Host "  ✅ 统计获取成功: 项目=$($stats.project_count), 构建=$($stats.build_count), 部署=$($stats.deploy_count)" -ForegroundColor Green
} else {
    Write-Host "  ⚠️  统计获取失败（可能无数据）" -ForegroundColor Yellow
}

# ======================================
# 3. 服务器管理 - 新增 SSH 主机
# ======================================
Write-Host "[3/8] 服务器管理 - 新增 SSH 主机" -ForegroundColor Yellow
$serverBody = @{
    name = "测试服务器-$(Get-Random -Maximum 9999)"
    type = "ssh"
    host = "192.168.1.100"
    port = 22
    username = "root"
    password = "test123"
    tags = "测试,自动化"
    remark = "自动化测试用的服务器"
}
$res = Post "/servers" $serverBody
$serverId = $null
if ($res -and $res.data.id) {
    $serverId = $res.data.id
    Write-Host "  ✅ 服务器创建成功，ID=$serverId" -ForegroundColor Green
} else {
    Write-Host "  ❌ 服务器创建失败" -ForegroundColor Red
}

# ======================================
# 4. 服务器管理 - 查询列表
# ======================================
Write-Host "[4/8] 服务器管理 - 查询列表" -ForegroundColor Yellow
$res = Get "/servers?size=10"
if ($res -and $res.data.total -ge 1) {
    Write-Host "  ✅ 服务器列表获取成功，共 $($res.data.total) 条" -ForegroundColor Green
} else {
    Write-Host "  ❌ 服务器列表获取失败" -ForegroundColor Red
}

# ======================================
# 5. 服务器管理 - 按类型查询（下拉选择用）
# ======================================
Write-Host "[5/8] 服务器管理 - 按类型查询(下拉)" -ForegroundColor Yellow
$res = Get "/servers/by-type/ssh"
if ($res -and $res.data -is [array]) {
    Write-Host "  ✅ 按类型查询成功，共 $($res.data.Count) 台 SSH 主机" -ForegroundColor Green
} else {
    Write-Host "  ⚠️  按类型查询结果为空" -ForegroundColor Yellow
}

# ======================================
# 6. 项目管理 - 新增项目
# ======================================
Write-Host "[6/8] 项目管理 - 新增项目" -ForegroundColor Yellow
$deployConfig = @{
    hosts = @("192.168.1.100:22")
    username = "deploy"
    password = "deploy123"
    source = "dist"
    target = "/var/www/html"
    parallel = $true
    pre_commands = @("echo pre")
    post_commands = @("echo post")
} | ConvertTo-Json

$projectBody = @{
    name = "测试项目-$(Get-Random -Maximum 9999)"
    type = "frontend"
    git_url = "https://github.com/test/test.git"
    git_branch = "main"
    deploy_type = "ssh"
    deploy_config = $deployConfig
}
$res = Post "/projects" $projectBody
$projectId = $null
if ($res -and $res.data.id) {
    $projectId = $res.data.id
    Write-Host "  ✅ 项目创建成功，ID=$projectId" -ForegroundColor Green
} else {
    Write-Host "  ❌ 项目创建失败" -ForegroundColor Red
}

# ======================================
# 7. 项目管理 - 查询列表
# ======================================
Write-Host "[7/8] 项目管理 - 查询列表" -ForegroundColor Yellow
$res = Get "/projects?size=10"
if ($res -and $res.data.total -ge 1) {
    Write-Host "  ✅ 项目列表获取成功，共 $($res.data.total) 个" -ForegroundColor Green
} else {
    Write-Host "  ❌ 项目列表获取失败" -ForegroundColor Red
}

# ======================================
# 8. 流水线管理 - 查询列表（空数据测试）
# ======================================
Write-Host "[8/8] 流水线 / 构建 / 部署 查询测试" -ForegroundColor Yellow
$p1 = Get "/pipelines?size=10"
$p2 = Get "/builds?size=10"
$p3 = Get "/deploys?size=10"
if ($p1 -and $p2 -and $p3) {
    Write-Host "  ✅ 流水线/构建/部署接口正常" -ForegroundColor Green
}

# ======================================
# 清理测试数据
# ======================================
Write-Host "`n[清理] 删除测试数据..." -ForegroundColor Yellow
if ($projectId) {
    $null = Delete "/projects/$projectId"
    Write-Host "  ✅ 测试项目已删除" -ForegroundColor Green
}
if ($serverId) {
    $null = Delete "/servers/$serverId"
    Write-Host "  ✅ 测试服务器已删除" -ForegroundColor Green
}

Write-Host "`n======================================" -ForegroundColor Cyan
Write-Host "  ✅ 全部测试完成！" -ForegroundColor Green
Write-Host "======================================`n" -ForegroundColor Cyan
