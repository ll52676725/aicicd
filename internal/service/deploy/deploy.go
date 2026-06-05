// Package deploy 提供多种部署策略的实现，
// 包括 SSH 远程部署、Docker 容器部署和 Kubernetes 编排部署。
// 通过 Deployer 接口统一部署和回滚操作，
// 由 DeployService 根据部署策略选择对应的部署器执行。
package deploy

import (
	"fmt"
	"time"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/service"
)

// Deployer 定义部署器的统一接口，所有部署策略必须实现该接口。
type Deployer interface {
	// Deploy 执行部署操作
	Deploy() error
	// Rollback 执行回滚操作
	Rollback() error
	// Name 返回部署器的名称标识
	Name() string
}

// DeployService 管理部署任务的执行和回滚。
// 根据部署策略选择对应的 Deployer 实现来完成部署操作。
type DeployService struct{}

// NewDeployService 创建并返回一个新的 DeployService 实例。
func NewDeployService() *DeployService {
	return &DeployService{}
}

// Execute 执行部署任务。
// 根据部署记录中的策略类型创建对应的部署器，执行部署操作，
// 并在完成后更新部署记录的状态和耗时。
//
// 参数:
//   - d: 部署记录，包含项目ID、构建ID、策略和配置等信息
func (s *DeployService) Execute(d *model.Deploy) {
	now := time.Now()
	d.StartedAt = &now
	model.DB.Save(d)

	model.DB.Model(d).Update("status", model.DeployStatusRunning)
	logger.L.Infof("[部署] 部署开始: deployID=%d, projectID=%d, strategy=%s", d.ID, d.ProjectID, d.Strategy)

	var deployer Deployer
	var err error

	switch d.Strategy {
	case model.DeployTypeSSH:
		deployer, err = NewSSHDeployer(d)
	case model.DeployTypeDocker:
		deployer, err = NewDockerDeployer(d)
	case model.DeployTypeK8s:
		deployer, err = NewK8sDeployer(d)
	default:
		err = fmt.Errorf("unsupported deploy strategy: %s", d.Strategy)
	}

	if err != nil {
		logger.L.Errorf("[部署] 创建部署器失败: deployID=%d, strategy=%s, err=%v", d.ID, d.Strategy, err)
		s.finishDeploy(d, model.DeployStatusFailed, err.Error())
		return
	}

	logger.L.Infof("[部署] 开始部署 [策略:%s] [部署ID:%d]", deployer.Name(), d.ID)

	if err := deployer.Deploy(); err != nil {
		logger.L.Errorf("[部署] 部署执行失败: deployID=%d, strategy=%s, err=%v", d.ID, d.Strategy, err)
		s.finishDeploy(d, model.DeployStatusFailed, err.Error())
		return
	}

	s.finishDeploy(d, model.DeployStatusSuccess, "")
}

// Rollback 执行部署回滚操作。
// 根据部署记录中的策略类型创建对应的部署器，执行回滚操作。
//
// 参数:
//   - d: 部署记录
//
// 返回:
//   - error: 不支持的策略或回滚执行失败时返回错误
func (s *DeployService) Rollback(d *model.Deploy) error {
	logger.L.Infof("[部署] 开始回滚: deployID=%d, strategy=%s", d.ID, d.Strategy)

	var deployer Deployer
	var err error

	switch d.Strategy {
	case model.DeployTypeSSH:
		deployer, err = NewSSHDeployer(d)
	case model.DeployTypeDocker:
		deployer, err = NewDockerDeployer(d)
	case model.DeployTypeK8s:
		deployer, err = NewK8sDeployer(d)
	default:
		return fmt.Errorf("unsupported deploy strategy: %s", d.Strategy)
	}

	if err != nil {
		logger.L.Errorf("[部署] 创建回滚部署器失败: deployID=%d, err=%v", d.ID, err)
		return err
	}

	if err := deployer.Rollback(); err != nil {
		logger.L.Errorf("[部署] 回滚执行失败: deployID=%d, err=%v", d.ID, err)
		return err
	}

	logger.L.Infof("[部署] 回滚完成: deployID=%d", d.ID)
	return nil
}

// finishDeploy 完成部署操作，更新部署记录的状态、耗时和错误信息。
//
// 参数:
//   - d: 部署记录
//   - status: 最终部署状态
//   - errMsg: 错误信息，为空表示部署成功
func (s *DeployService) finishDeploy(d *model.Deploy, status, errMsg string) {
	now := time.Now()
	duration := int64(0)
	if d.StartedAt != nil {
		duration = int64(now.Sub(*d.StartedAt).Seconds())
	}

	updates := map[string]interface{}{
		"status":      status,
		"finished_at": now,
		"duration":    duration,
	}
	if errMsg != "" {
		updates["log"] = errMsg
	}

	model.DB.Model(d).Updates(updates)

	logger.L.Infof("[部署] 部署完成: deployID=%d, strategy=%s, status=%s, duration=%ds", d.ID, d.Strategy, status, duration)

	service.OnDeployComplete(d.UserID, d.ID, status == model.DeployStatusSuccess, duration)
}

// getGlobalSSHConfig 获取全局 SSH 配置，包括默认超时时间和端口号。
// 如果全局配置不可用，则返回默认值（30秒超时，22端口）。
//
// 返回:
//   - timeout: SSH 连接超时时间
//   - port: SSH 默认端口号
func getGlobalSSHConfig() (timeout time.Duration, port int) {
	if config.GlobalConfig != nil {
		timeout = config.GlobalConfig.Integrations.SSH.GetTimeout()
		port = config.GlobalConfig.Integrations.SSH.DefaultPort
	} else {
		timeout = 30 * time.Second
		port = 22
	}
	return
}
