@echo off
chcp 65001 >nul
setlocal

echo ========================================
echo       CI/CD 服务启动脚本 (Windows)
echo ========================================

set CICD_HOME=%~dp0
set CONFIG_FILE=%CICD_HOME%configs\config.yaml

cd /d "%CICD_HOME%"

echo [1/3] 检查配置文件...
if not exist "%CONFIG_FILE%" (
    echo 配置文件不存在，使用默认配置
    copy configs\config.example.yaml configs\config.yaml
)

echo [2/3] 检查数据目录...
if not exist "data" mkdir data

echo [3/3] 启动服务...
echo.
echo   服务地址: http://localhost:8080
echo   管理账号: admin / admin123
echo.
echo 按 Ctrl+C 停止服务
echo ========================================

cicd-server.exe --config "%CONFIG_FILE%"

endlocal
