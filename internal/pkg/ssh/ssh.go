// Package ssh 提供 SSH 客户端封装功能
// 支持远程命令执行、文件上传、连接测试等操作，
// 支持密码认证和密钥认证两种方式。
package ssh

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/ssh"
)

// Client SSH 客户端包装器
// 封装底层 ssh.Client 并提供便捷方法
type Client struct {
	// client 底层 SSH 客户端实例
	client *ssh.Client
	// host 远程主机地址（host:port）
	host string
}

// SSHConfig SSH 连接配置
// 包含建立 SSH 连接所需的所有参数
type SSHConfig struct {
	// Host 远程主机地址
	Host string
	// Port SSH 端口，默认 22
	Port int
	// Username 登录用户名
	Username string
	// Password 登录密码（与 KeyPath 二选一）
	Password string
	// KeyPath 私钥文件路径（与 Password 二选一）
	KeyPath string
	// Timeout 连接超时时间，默认 30 秒
	Timeout time.Duration
}

// NewClient 创建新的 SSH 客户端连接
//
// 参数:
//   - cfg: SSH 连接配置
//
// 返回:
//   - *Client: 成功时返回 SSH 客户端实例
//   - error: 连接失败时返回错误信息
func NewClient(cfg SSHConfig) (*Client, error) {
	// 设置默认端口
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	// 设置默认超时时间
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}

	var authMethods []ssh.AuthMethod

	// 优先使用密钥认证
	if cfg.KeyPath != "" {
		// 读取私钥文件
		key, err := os.ReadFile(cfg.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("read private key: %w", err)
		}
		// 解析私钥
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	// 添加密码认证（如果提供）
	if cfg.Password != "" {
		authMethods = append(authMethods, ssh.Password(cfg.Password))
	}

	// 确保至少有一种认证方式
	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no auth method provided")
	}

	// 构建 SSH 客户端配置
	config := &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 跳过主机密钥验证
		Timeout:         cfg.Timeout,
	}

	// 建立 SSH 连接
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	return &Client{
		client: client,
		host:   addr,
	}, nil
}

// RunCommand 执行远程命令并返回完整输出
//
// 参数:
//   - cmd: 要执行的命令字符串
//
// 返回:
//   - string: 命令输出（stdout + stderr）
//   - int: 命令退出码，-1 表示执行错误
//   - error: 执行失败时返回错误信息
func (c *Client) RunCommand(cmd string) (string, int, error) {
	// 创建新的会话
	session, err := c.client.NewSession()
	if err != nil {
		return "", -1, fmt.Errorf("new session: %w", err)
	}
	defer session.Close()

	// 捕获标准输出和标准错误
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	// 执行命令
	err = session.Run(cmd)
	exitCode := 0
	if err != nil {
		// 尝试提取退出码
		if exitErr, ok := err.(*ssh.ExitError); ok {
			exitCode = exitErr.ExitStatus()
		} else {
			// 非退出错误，直接返回
			return "", -1, fmt.Errorf("run command: %w", err)
		}
	}

	// 合并 stdout 和 stderr 输出
	output := stdout.String()
	if stderr.Len() > 0 {
		output += "\n" + stderr.String()
	}

	return output, exitCode, nil
}

// RunCommandStream 执行远程命令并流式输出
// 将命令的 stdout 和 stderr 实时写入指定的 writer
//
// 参数:
//   - cmd: 要执行的命令字符串
//   - writer: 用于接收命令输出的写入器
//
// 返回:
//   - error: 执行失败时返回错误信息
func (c *Client) RunCommandStream(cmd string, writer io.Writer) error {
	// 创建新的会话
	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("new session: %w", err)
	}
	defer session.Close()

	// 将输出重定向到指定的 writer
	session.Stdout = writer
	session.Stderr = writer

	// 执行命令并阻塞直到完成
	return session.Run(cmd)
}

// UploadFile 通过 SCP 上传本地文件到远程服务器
//
// 参数:
//   - localPath: 本地文件路径
//   - remotePath: 远程目标路径（包含文件名）
//
// 返回:
//   - error: 上传失败时返回错误信息
func (c *Client) UploadFile(localPath, remotePath string) error {
	// 创建新的会话
	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("new session: %w", err)
	}
	defer session.Close()

	// 打开本地文件
	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local file: %w", err)
	}
	defer f.Close()

	// 获取文件信息（权限、大小等）
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat local file: %w", err)
	}

	src := f
	dst := remotePath

	// 在 goroutine 中通过 SCP 协议发送文件数据
	go func() {
		// 获取标准输入管道，用于向远程 scp 进程发送数据
		w, _ := session.StdinPipe()
		defer w.Close()
		// 发送 SCP 协议头部：C<权限> <大小> <文件名>
		fmt.Fprintf(w, "C%04o %d %s\n", fi.Mode().Perm(), fi.Size(), filepath.Base(dst))
		// 发送文件内容
		io.Copy(w, src)
		// 发送结束标志
		fmt.Fprint(w, "\x00")
	}()

	// 在远程执行 scp -t 命令接收文件，先确保目标目录存在
	if err := session.Run(fmt.Sprintf("mkdir -p %s && scp -t %s", filepath.Dir(dst), filepath.Dir(dst))); err != nil {
		return fmt.Errorf("scp run: %w", err)
	}

	return nil
}

// UploadContent 通过 SCP 上传字节内容到远程服务器
// 直接将内存中的数据写入远程文件
//
// 参数:
//   - content: 要上传的字节内容
//   - remotePath: 远程目标路径（包含文件名）
//
// 返回:
//   - error: 上传失败时返回错误信息
func (c *Client) UploadContent(content []byte, remotePath string) error {
	// 创建新的会话
	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("new session: %w", err)
	}
	defer session.Close()

	// 确保远程目录存在
	dirCmd := fmt.Sprintf("mkdir -p %s", filepath.Dir(remotePath))
	if out, code, err := c.RunCommand(dirCmd); err != nil || code != 0 {
		return fmt.Errorf("mkdir: %s: %w", out, err)
	}

	// 在 goroutine 中通过 SCP 协议发送文件内容
	go func() {
		// 获取标准输入管道
		w, _ := session.StdinPipe()
		defer w.Close()
		// 发送 SCP 协议头部，权限固定为 0644
		fmt.Fprintf(w, "C0644 %d %s\n", len(content), filepath.Base(remotePath))
		// 发送文件内容
		w.Write(content)
		// 发送结束标志
		fmt.Fprint(w, "\x00")
	}()

	// 在远程执行 scp -t 命令接收文件
	if err := session.Run(fmt.Sprintf("scp -t %s", filepath.Dir(remotePath))); err != nil {
		return fmt.Errorf("scp run: %w", err)
	}

	return nil
}

// Close 关闭 SSH 连接
//
// 返回:
//   - error: 关闭失败时返回错误信息
func (c *Client) Close() error {
	return c.client.Close()
}

// Host 获取远程主机地址
//
// 返回:
//   - string: 远程主机地址（host:port）
func (c *Client) Host() string {
	return c.host
}

// CheckConnection 测试 SSH 连接是否可用
// 创建连接后立即关闭，用于验证配置是否正确
//
// 参数:
//   - host: 远程主机地址
//   - port: SSH 端口
//   - username: 登录用户名
//   - password: 登录密码
//   - keyPath: 私钥文件路径
//   - timeout: 连接超时时间
//
// 返回:
//   - error: 连接失败时返回错误信息
func CheckConnection(host string, port int, username, password, keyPath string, timeout time.Duration) error {
	cfg := SSHConfig{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		KeyPath:  keyPath,
		Timeout:  timeout,
	}
	client, err := NewClient(cfg)
	if err != nil {
		return err
	}
	// 测试成功后立即关闭连接
	return client.Close()
}

// ParseHostPort 解析地址字符串为主机和端口
// 如果地址中不包含端口，则使用默认端口 22
//
// 参数:
//   - addr: 地址字符串，格式为 host 或 host:port
//
// 返回:
//   - string: 主机地址
//   - int: 端口号
func ParseHostPort(addr string) (string, int) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		// 解析失败说明没有端口，返回默认端口
		return addr, 22
	}
	port := 22
	// 解析端口字符串
	fmt.Sscanf(portStr, "%d", &port)
	return host, port
}
