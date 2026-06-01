// Package git 提供 Git 命令的封装功能
// 通过调用系统 git 命令实现仓库的克隆、拉取、
// 切换分支、获取提交信息等常用操作。
package git

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// GitResult Git 命令执行结果
// 包含输出内容、退出码和错误信息
type GitResult struct {
	Output   string // 命令输出内容（stdout + stderr）
	ExitCode int    // 命令退出码，-1 表示执行错误
	Err      error  // 执行过程中发生的错误
}

// isWindows 判断当前操作系统是否为 Windows
func isWindows() bool {
	return runtime.GOOS == "windows"
}

// decodeGBK 将 GBK 编码的字节转换为 UTF-8
func decodeGBK(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	reader := transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder())
	result, err := io.ReadAll(reader)
	if err != nil {
		return string(data)
	}

	result = bytes.TrimPrefix(result, []byte{0xEF, 0xBB, 0xBF})

	return string(result)
}

// runGit 执行 git 命令并返回结果
// Windows 系统自动处理 GBK 编码转换为 UTF-8
//
// 参数:
//   - args: git 命令参数列表
//
// 返回:
//   - GitResult: 命令执行结果
func runGit(args ...string) GitResult {
	cmd := exec.Command("git", args...)
	output, err := cmd.CombinedOutput()

	outputStr := string(output)
	if isWindows() && len(output) > 0 {
		outputStr = decodeGBK(output)
	}

	result := GitResult{
		Output: strings.TrimSpace(outputStr),
	}
	if err != nil {
		result.ExitCode = -1
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		}

		errMsg := err.Error()
		if isWindows() {
			errMsg = decodeGBK([]byte(errMsg))
		}
		result.Err = fmt.Errorf("%s (退出码 %d)", errMsg, result.ExitCode)
	}
	return result
}

// Clone 克隆 Git 仓库
//
// 参数:
//   - repoURL: 仓库地址
//   - branch: 要克隆的分支，为空则克隆默认分支
//   - dest: 本地目标目录
//   - depth: 克隆深度，大于 0 时执行浅克隆
//
// 返回:
//   - GitResult: 命令执行结果
func Clone(repoURL, branch, dest string, depth int) GitResult {
	args := []string{"clone"}
	if depth > 0 {
		args = append(args, "--depth", fmt.Sprintf("%d", depth))
	}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, repoURL, dest)
	return runGit(args...)
}

// Pull 拉取远程仓库更新，使用 --rebase 参数避免产生合并提交
//
// 参数:
//   - repoPath: 本地仓库路径
//   - branch: 要拉取的分支，为空则拉取当前分支
//
// 返回:
//   - GitResult: 命令执行结果
func Pull(repoPath, branch string) GitResult {
	args := []string{"-C", repoPath, "pull", "--rebase"}
	if branch != "" {
		args = append(args, "origin", branch)
	}
	return runGit(args...)
}

// Checkout 切换到指定分支
//
// 参数:
//   - repoPath: 本地仓库路径
//   - branch: 目标分支名称
//
// 返回:
//   - GitResult: 命令执行结果
func Checkout(repoPath, branch string) GitResult {
	return runGit("-C", repoPath, "checkout", branch)
}

// GetCommitHash 获取当前分支的最新提交哈希
//
// 参数:
//   - repoPath: 本地仓库路径
//
// 返回:
//   - string: 提交哈希（短格式）
//   - error: 获取失败时返回错误
func GetCommitHash(repoPath string) (string, error) {
	result := runGit("-C", repoPath, "rev-parse", "--short", "HEAD")
	if result.Err != nil {
		return "", fmt.Errorf("get commit hash: %w", result.Err)
	}
	return result.Output, nil
}

// GetRemoteURL 获取远程仓库地址
//
// 参数:
//   - repoPath: 本地仓库路径
//
// 返回:
//   - string: 远程仓库地址
//   - error: 获取失败时返回错误
func GetRemoteURL(repoPath string) (string, error) {
	result := runGit("-C", repoPath, "remote", "get-url", "origin")
	if result.Err != nil {
		return "", fmt.Errorf("get remote url: %w", result.Err)
	}
	return result.Output, nil
}

// GetBranch 获取当前分支名称
//
// 参数:
//   - repoPath: 本地仓库路径
//
// 返回:
//   - string: 当前分支名称
//   - error: 获取失败时返回错误
func GetBranch(repoPath string) (string, error) {
	result := runGit("-C", repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	if result.Err != nil {
		return "", fmt.Errorf("get branch: %w", result.Err)
	}
	return result.Output, nil
}
