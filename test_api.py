import requests
import json

BASE_URL = "http://localhost:8080/api/v1"
token = None
session = requests.Session()

def print_ok(msg):
    print(f"  \u2705 {msg}")

def print_err(msg):
    print(f"  \u274c {msg}")

def print_warn(msg):
    print(f"  \u26a0\ufe0f  {msg}")

def post(path, data=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    r = session.post(f"{BASE_URL}{path}", json=data, headers=headers)
    try:
        return r.json()
    except:
        return {"error": r.text}

def get(path):
    headers = {}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    r = session.get(f"{BASE_URL}{path}", headers=headers)
    try:
        return r.json()
    except:
        return {"error": r.text}

def delete(path):
    headers = {}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    r = session.delete(f"{BASE_URL}{path}", headers=headers)
    try:
        return r.json()
    except:
        return {"error": r.text}

print("\n" + "="*50)
print("  CI/CD API 自动化测试")
print("="*50 + "\n")

# 1. 登录
print("[1/9] 登录测试")
res = post("/auth/login", {"username": "admin", "password": "admin123"})
if res.get("data", {}).get("token"):
    token = res["data"]["token"]
    print_ok(f"登录成功，Token长度: {len(token)}")
else:
    print_err(f"登录失败: {res}")
    exit(1)

# 2. 仪表盘
print("[2/9] 仪表盘统计")
res = get("/dashboard/stats")
if "data" in res:
    d = res["data"]
    print_ok(f"项目:{d.get('project_count',0)}, 构建:{d.get('build_count',0)}, 部署:{d.get('deploy_count',0)}")
else:
    print_warn("统计返回格式异常")

# 3. 服务器列表
print("[3/9] 服务器列表")
res = get("/servers")
if "data" in res:
    print_ok(f"查询成功，共 {res['data'].get('total', 0)} 台服务器")
else:
    print_err(f"查询失败: {res}")

# 4. 新增 SSH 服务器
print("[4/9] 新增 SSH 服务器")
res = post("/servers", {
    "name": "测试服务器",
    "type": "ssh",
    "host": "192.168.1.100",
    "port": 22,
    "username": "root",
    "password": "test123",
    "tags": "测试",
    "remark": "自动化测试"
})
server_id = None
if res.get("data", {}).get("id"):
    server_id = res["data"]["id"]
    print_ok(f"创建成功，ID={server_id}")
else:
    print_err(f"创建失败: {res}")

# 5. 按类型查询服务器（下拉选择）
print("[5/9] 按类型查询服务器(下拉)")
res = get("/servers/by-type/ssh")
if isinstance(res.get("data"), list):
    print_ok(f"查询成功，共 {len(res['data'])} 台 SSH 主机")
else:
    print_warn("查询结果格式可能有变化")

# 6. 连通性测试（SSH）
print("[6/9] SSH 连通性测试")
if server_id:
    res = post(f"/servers/{server_id}/test")
    if "data" in res:
        print_ok(f"测试完成: {res['data'].get('message', '')}")
    else:
        print_err(f"测试失败: {res}")
else:
    print_warn("跳过（无服务器ID）")

# 7. 新增项目
print("[7/9] 新增项目")
deploy_cfg = json.dumps({
    "hosts": ["192.168.1.100:22"],
    "username": "deploy",
    "password": "deploy123",
    "source": "dist",
    "target": "/var/www/html",
    "parallel": True
})
res = post("/projects", {
    "name": "测试项目",
    "type": "frontend",
    "git_url": "https://github.com/test/test.git",
    "git_branch": "main",
    "deploy_type": "ssh",
    "deploy_config": deploy_cfg
})
project_id = None
if res.get("data", {}).get("id"):
    project_id = res["data"]["id"]
    print_ok(f"创建成功，ID={project_id}")
else:
    print_err(f"创建失败: {res}")

# 8. 项目列表
print("[8/9] 项目列表")
res = get("/projects")
if "data" in res:
    print_ok(f"查询成功，共 {res['data'].get('total', 0)} 个项目")
else:
    print_err(f"查询失败: {res}")

# 9. 其他接口连通性（流水线/构建/部署）
print("[9/9] 流水线/构建/部署 接口连通性")
r1 = get("/pipelines")
r2 = get("/builds")
r3 = get("/deploys")
if "data" in r1 and "data" in r2 and "data" in r3:
    print_ok("所有接口连通正常")
else:
    print_err("部分接口异常")

# 清理
print("\n[清理] 删除测试数据...")
if project_id:
    delete(f"/projects/{project_id}")
    print_ok("测试项目已删除")
if server_id:
    delete(f"/servers/{server_id}")
    print_ok("测试服务器已删除")

print("\n" + "="*50)
print("  \u2705 全部测试完成！")
print("="*50 + "\n")
