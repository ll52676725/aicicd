#!/bin/bash
set -e

echo "========================================"
echo "      CI/CD 服务启动脚本 (Linux)"
echo "========================================"

CICD_HOME="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONFIG_FILE="${CICD_HOME}/configs/config.yaml"

cd "${CICD_HOME}"

echo "[1/3] 检查配置文件..."
if [ ! -f "${CONFIG_FILE}" ]; then
    echo "配置文件不存在，使用默认配置"
    cp configs/config.example.yaml configs/config.yaml
fi

echo "[2/3] 检查数据目录..."
mkdir -p data

echo "[3/3] 启动服务..."
echo ""
echo "  服务地址: http://localhost:8080"
echo "  管理账号: admin / admin123"
echo ""
echo "按 Ctrl+C 停止服务"
echo "========================================"

./cicd-server --config "${CONFIG_FILE}"
