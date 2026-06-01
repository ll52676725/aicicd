package deploy

import (
	"context"
	"fmt"
	"time"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"gopkg.in/yaml.v3"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	appsv1client "k8s.io/client-go/kubernetes/typed/apps/v1"
	"k8s.io/client-go/tools/clientcmd"
)

// K8sDeployer 通过 Kubernetes API 部署应用。
// 支持 Deployment 的创建和更新，可自动配置 Service 和滚动更新策略。
type K8sDeployer struct {
	deploy    *model.Deploy         // 关联的部署记录
	project   *model.Project        // 关联的项目信息
	config    *K8sDeployConfig      // K8s 部署配置
	clientset *kubernetes.Clientset // Kubernetes 客户端连接
}

// K8sDeployConfig 定义 Kubernetes 部署的配置参数。
type K8sDeployConfig struct {
	Namespace      string            `yaml:"namespace"`       // 命名空间，为空则使用 default
	Deployment     string            `yaml:"deployment"`      // Deployment 名称，为空则使用项目名称
	Image          string            `yaml:"image"`           // 镜像名称，为空则使用项目名称
	ImageTag       string            `yaml:"image_tag"`       // 镜像标签，为空则使用 build-{构建ID}
	Replicas       int32             `yaml:"replicas"`        // 副本数量，为0则默认1
	ContainerName  string            `yaml:"container_name"`  // 容器名称，为空则使用项目名称
	ContainerPort  int32             `yaml:"container_port"`  // 容器监听端口
	EnvVars        map[string]string `yaml:"env_vars"`        // 环境变量键值对
	Resources      *ResourceConfig   `yaml:"resources"`       // 资源限制配置
	Strategy       string            `yaml:"strategy"`        // 部署策略
	MaxSurge       string            `yaml:"max_surge"`       // 滚动更新最大超出副本数，默认25%
	MaxUnavailable string            `yaml:"max_unavailable"` // 滚动更新最大不可用副本数，默认25%
	ServiceName    string            `yaml:"service_name"`    // Service 名称，为空则不创建 Service
	ServicePort    int32             `yaml:"service_port"`    // Service 端口，为空则使用 ContainerPort
	IngressHost    string            `yaml:"ingress_host"`    // Ingress 域名，为空则不创建 Ingress
}

// ResourceConfig 定义 Kubernetes 容器的资源请求和限制。
type ResourceConfig struct {
	RequestsCPU    string `yaml:"requests_cpu"`    // CPU 请求量，如 "100m"
	RequestsMemory string `yaml:"requests_memory"` // 内存请求量，如 "128Mi"
	LimitsCPU      string `yaml:"limits_cpu"`      // CPU 限制量，如 "500m"
	LimitsMemory   string `yaml:"limits_memory"`   // 内存限制量，如 "512Mi"
}

// NewK8sDeployer 创建一个新的 Kubernetes 部署器。
// 从部署记录和项目配置中解析 K8s 部署参数，并初始化 K8s 客户端。
//
// 参数:
//   - d: 部署记录
//
// 返回:
//   - *K8sDeployer: 创建的 K8s 部署器
//   - error: 项目不存在、配置解析失败或 K8s 客户端创建失败时返回错误
func NewK8sDeployer(d *model.Deploy) (*K8sDeployer, error) {
	var project model.Project
	if err := model.DB.First(&project, d.ProjectID).Error; err != nil {
		logger.L.Errorf("[K8s部署] 查询项目失败: projectID=%d, err=%v", d.ProjectID, err)
		return nil, fmt.Errorf("project not found: %w", err)
	}

	cfg := &K8sDeployConfig{}
	if d.Config != "" {
		if err := yaml.Unmarshal([]byte(d.Config), cfg); err != nil {
			logger.L.Errorf("[K8s部署] 解析部署配置失败: deployID=%d, err=%v", d.ID, err)
			return nil, fmt.Errorf("parse k8s deploy config: %w", err)
		}
	}

	if project.DeployCfg != "" && cfg.Deployment == "" {
		if err := yaml.Unmarshal([]byte(project.DeployCfg), cfg); err != nil {
			logger.L.Errorf("[K8s部署] 解析项目部署配置失败: projectID=%d, err=%v", d.ProjectID, err)
			return nil, fmt.Errorf("parse project deploy config: %w", err)
		}
	}

	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.Replicas == 0 {
		cfg.Replicas = 1
	}
	if cfg.ContainerName == "" {
		cfg.ContainerName = project.Name
	}
	if cfg.Deployment == "" {
		cfg.Deployment = project.Name
	}

	clientset, err := createK8sClient()
	if err != nil {
		logger.L.Errorf("[K8s部署] 创建K8s客户端失败: err=%v", err)
		return nil, fmt.Errorf("create k8s client: %w", err)
	}

	logger.L.Infof("[K8s部署] 部署器初始化完成: deployID=%d, namespace=%s, deployment=%s", d.ID, cfg.Namespace, cfg.Deployment)

	return &K8sDeployer{
		deploy:    d,
		project:   &project,
		config:    cfg,
		clientset: clientset,
	}, nil
}

// createK8sClient 创建 Kubernetes 客户端连接。
// 优先使用全局配置中的 kubeconfig 路径，否则使用默认配置。
//
// 返回:
//   - *kubernetes.Clientset: K8s 客户端连接
//   - error: 配置加载或客户端创建失败时返回错误
func createK8sClient() (*kubernetes.Clientset, error) {
	kubeconfig := ""
	if config.GlobalConfig != nil {
		kubeconfig = config.GlobalConfig.Integrations.Kubernetes.Kubeconfig
	}

	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		loadingRules.ExplicitPath = kubeconfig
	}

	configOverrides := &clientcmd.ConfigOverrides{}
	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)

	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		logger.L.Errorf("[K8s部署] 获取K8s REST配置失败: kubeconfig=%s, err=%v", kubeconfig, err)
		return nil, fmt.Errorf("get rest config: %w", err)
	}

	return kubernetes.NewForConfig(restConfig)
}

// Name 返回部署器的名称标识。
func (k *K8sDeployer) Name() string {
	return "Kubernetes部署"
}

// Deploy 执行 Kubernetes 部署操作。
// 如果目标 Deployment 不存在则创建，存在则更新。
//
// 返回:
//   - error: 部署创建或更新失败时返回错误
func (k *K8sDeployer) Deploy() error {
	ctx := context.Background()

	deployments := k.clientset.AppsV1().Deployments(k.config.Namespace)

	existing, err := deployments.Get(ctx, k.config.Deployment, metav1.GetOptions{})
	if err != nil {
		logger.L.Infof("[K8s部署] Deployment不存在，将创建: %s/%s", k.config.Namespace, k.config.Deployment)
		return k.createDeployment(ctx, deployments)
	}

	return k.updateDeployment(ctx, existing, deployments)
}

// createDeployment 创建新的 Kubernetes Deployment 资源。
// 如果配置了 ServiceName，还会创建对应的 Service。
//
// 参数:
//   - ctx: 上下文
//   - deployments: Deployment 操作接口
//
// 返回:
//   - error: Deployment 创建失败时返回错误
func (k *K8sDeployer) createDeployment(ctx context.Context, deployments appsv1client.DeploymentInterface) error {
	deployment := k.buildDeployment()

	logger.L.Infof("[K8s部署] 创建K8s Deployment: %s/%s", k.config.Namespace, k.config.Deployment)

	result, err := deployments.Create(ctx, deployment, metav1.CreateOptions{})
	if err != nil {
		logger.L.Errorf("[K8s部署] Deployment创建失败: %s/%s, err=%v", k.config.Namespace, k.config.Deployment, err)
		return fmt.Errorf("create deployment: %w", err)
	}

	logger.L.Infof("[K8s部署] Deployment创建成功: %s", result.Name)

	if k.config.ServiceName != "" {
		if err := k.createService(ctx); err != nil {
			logger.L.Warnf("[K8s部署] 创建Service失败(非致命): %v", err)
		}
	}

	return nil
}

// updateDeployment 更新已有的 Kubernetes Deployment。
// 更新容器镜像、副本数和滚动更新策略，并等待滚动更新完成。
//
// 参数:
//   - ctx: 上下文
//   - existing: 现有的 Deployment 资源
//   - deployments: Deployment 操作接口
//
// 返回:
//   - error: Deployment 更新或滚动更新超时时返回错误
func (k *K8sDeployer) updateDeployment(ctx context.Context, existing *appsv1.Deployment, deployments appsv1client.DeploymentInterface) error {
	imageRef := k.getImageRef()

	for i := range existing.Spec.Template.Spec.Containers {
		if existing.Spec.Template.Spec.Containers[i].Name == k.config.ContainerName {
			existing.Spec.Template.Spec.Containers[i].Image = imageRef
		}
	}

	existing.Spec.Replicas = &k.config.Replicas

	maxSurge := k.config.MaxSurge
	if maxSurge == "" {
		maxSurge = "25%"
	}
	maxUnavailable := k.config.MaxUnavailable
	if maxUnavailable == "" {
		maxUnavailable = "25%"
	}
	maxSurgeVal := intstr.FromString(maxSurge)
	maxUnavailableVal := intstr.FromString(maxUnavailable)
	existing.Spec.Strategy.RollingUpdate = &appsv1.RollingUpdateDeployment{
		MaxSurge:       &maxSurgeVal,
		MaxUnavailable: &maxUnavailableVal,
	}
	existing.Spec.Strategy.Type = appsv1.RollingUpdateDeploymentStrategyType

	logger.L.Infof("[K8s部署] 更新K8s Deployment: %s/%s, 镜像: %s", k.config.Namespace, k.config.Deployment, imageRef)

	result, err := deployments.Update(ctx, existing, metav1.UpdateOptions{})
	if err != nil {
		logger.L.Errorf("[K8s部署] Deployment更新失败: %s/%s, err=%v", k.config.Namespace, k.config.Deployment, err)
		return fmt.Errorf("update deployment: %w", err)
	}

	logger.L.Infof("[K8s部署] Deployment更新成功: %s", result.Name)

	return k.waitForRollout(ctx, deployments)
}

// createService 创建 Kubernetes Service 资源，将流量路由到 Deployment 的 Pod。
//
// 参数:
//   - ctx: 上下文
//
// 返回:
//   - error: Service 创建失败时返回错误
func (k *K8sDeployer) createService(ctx context.Context) error {
	services := k.clientset.CoreV1().Services(k.config.Namespace)

	servicePort := k.config.ServicePort
	if servicePort == 0 {
		servicePort = k.config.ContainerPort
	}

	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name: k.config.ServiceName,
			Labels: map[string]string{
				"app": k.config.Deployment,
			},
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{
				"app": k.config.Deployment,
			},
			Ports: []corev1.ServicePort{
				{
					Port:       servicePort,
					TargetPort: intstr.FromInt(int(k.config.ContainerPort)),
					Protocol:   corev1.ProtocolTCP,
				},
			},
			Type: corev1.ServiceTypeClusterIP,
		},
	}

	_, err := services.Create(ctx, svc, metav1.CreateOptions{})
	if err != nil {
		logger.L.Errorf("[K8s部署] Service创建失败: %s/%s, err=%v", k.config.Namespace, k.config.ServiceName, err)
		return fmt.Errorf("create service: %w", err)
	}

	logger.L.Infof("[K8s部署] Service创建成功: %s/%s", k.config.Namespace, k.config.ServiceName)
	return nil
}

// waitForRollout 等待 Kubernetes Deployment 滚动更新完成。
// 每5秒检查一次更新状态，超时时间为5分钟。
//
// 参数:
//   - ctx: 上下文
//   - deployments: Deployment 操作接口
//
// 返回:
//   - error: 滚动更新超时时返回错误
func (k *K8sDeployer) waitForRollout(ctx context.Context, deployments appsv1client.DeploymentInterface) error {
	logger.L.Infof("[K8s部署] 等待滚动更新完成...")

	timeout := time.After(5 * time.Minute)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-timeout:
			logger.L.Errorf("[K8s部署] 滚动更新超时: %s/%s", k.config.Namespace, k.config.Deployment)
			return fmt.Errorf("rollout timed out after 5 minutes")
		case <-ticker.C:
			dep, err := deployments.Get(ctx, k.config.Deployment, metav1.GetOptions{})
			if err != nil {
				continue
			}

			if dep.Status.UpdatedReplicas == *dep.Spec.Replicas &&
				dep.Status.Replicas == *dep.Spec.Replicas &&
				dep.Status.AvailableReplicas == *dep.Spec.Replicas {
				logger.L.Infof("[K8s部署] 滚动更新完成: %s", k.config.Deployment)
				return nil
			}

			logger.L.Infof("[K8s部署] 滚动更新中: updated=%d/%d, available=%d/%d",
				dep.Status.UpdatedReplicas, *dep.Spec.Replicas,
				dep.Status.AvailableReplicas, *dep.Spec.Replicas)
		}
	}
}

// Rollback 执行 Kubernetes 部署的回滚操作。
// 通过查找历史 ReplicaSet 中的镜像版本来回滚 Deployment。
//
// 返回:
//   - error: Deployment 查找、回滚或更新失败时返回错误
func (k *K8sDeployer) Rollback() error {
	ctx := context.Background()

	logger.L.Infof("[K8s部署] 开始回滚: %s/%s", k.config.Namespace, k.config.Deployment)

	deployments := k.clientset.AppsV1().Deployments(k.config.Namespace)

	current, err := deployments.Get(ctx, k.config.Deployment, metav1.GetOptions{})
	if err != nil {
		logger.L.Errorf("[K8s部署] 获取当前Deployment失败: %s/%s, err=%v", k.config.Namespace, k.config.Deployment, err)
		return fmt.Errorf("get current deployment: %w", err)
	}

	replicaSets, err := k.clientset.AppsV1().ReplicaSets(k.config.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("app=%s", k.config.Deployment),
	})
	if err != nil {
		logger.L.Errorf("[K8s部署] 查询ReplicaSet失败: %s/%s, err=%v", k.config.Namespace, k.config.Deployment, err)
		return fmt.Errorf("list replicasets: %w", err)
	}

	for _, rs := range replicaSets.Items {
		for _, owner := range rs.OwnerReferences {
			if owner.UID == current.UID {
				continue
			}
			for _, c := range rs.Spec.Template.Spec.Containers {
				if c.Name == k.config.ContainerName {
					for i := range current.Spec.Template.Spec.Containers {
						if current.Spec.Template.Spec.Containers[i].Name == k.config.ContainerName {
							current.Spec.Template.Spec.Containers[i].Image = c.Image
						}
					}
				}
			}
		}
	}

	_, err = deployments.Update(ctx, current, metav1.UpdateOptions{})
	if err != nil {
		logger.L.Errorf("[K8s部署] 回滚更新Deployment失败: %s/%s, err=%v", k.config.Namespace, k.config.Deployment, err)
		return fmt.Errorf("rollback deployment: %w", err)
	}

	model.DB.Model(k.deploy).Update("status", model.DeployStatusRollback)
	logger.L.Infof("[K8s部署] K8s Deployment回滚成功: %s", k.config.Deployment)
	return nil
}

// buildDeployment 构建完整的 Kubernetes Deployment 资源定义。
// 包含容器配置、环境变量、端口、资源限制和滚动更新策略。
func (k *K8sDeployer) buildDeployment() *appsv1.Deployment {
	imageRef := k.getImageRef()

	envVars := []corev1.EnvVar{}
	for key, val := range k.config.EnvVars {
		envVars = append(envVars, corev1.EnvVar{
			Name:  key,
			Value: val,
		})
	}

	containerPorts := []corev1.ContainerPort{}
	if k.config.ContainerPort > 0 {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			ContainerPort: k.config.ContainerPort,
		})
	}

	resources := corev1.ResourceRequirements{}
	if k.config.Resources != nil {
		resources = buildK8sResourceRequirements(k.config.Resources)
	}

	maxSurge := "25%"
	maxUnavailable := "25%"
	if k.config.MaxSurge != "" {
		maxSurge = k.config.MaxSurge
	}
	if k.config.MaxUnavailable != "" {
		maxUnavailable = k.config.MaxUnavailable
	}
	maxSurgeVal := intstr.FromString(maxSurge)
	maxUnavailableVal := intstr.FromString(maxUnavailable)

	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: k.config.Deployment,
			Labels: map[string]string{
				"app": k.config.Deployment,
			},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &k.config.Replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": k.config.Deployment,
				},
			},
			Strategy: appsv1.DeploymentStrategy{
				Type: appsv1.RollingUpdateDeploymentStrategyType,
				RollingUpdate: &appsv1.RollingUpdateDeployment{
					MaxSurge:       &maxSurgeVal,
					MaxUnavailable: &maxUnavailableVal,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": k.config.Deployment,
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:      k.config.ContainerName,
							Image:     imageRef,
							Env:       envVars,
							Ports:     containerPorts,
							Resources: resources,
						},
					},
				},
			},
		},
	}
}

// getImageRef 获取完整的容器镜像引用，格式为 {镜像名}:{标签}。
// 如果未配置镜像名则使用项目名称，未配置标签则使用 build-{构建ID}。
func (k *K8sDeployer) getImageRef() string {
	imageName := k.config.Image
	if imageName == "" {
		imageName = k.project.Name
	}
	tag := k.config.ImageTag
	if tag == "" {
		tag = fmt.Sprintf("build-%d", k.deploy.BuildID)
	}
	return fmt.Sprintf("%s:%s", imageName, tag)
}

// buildK8sResourceRequirements 根据配置构建 Kubernetes 资源请求和限制。
// 解析 CPU 和内存的请求量与限制量。
//
// 参数:
//   - cfg: 资源配置
//
// 返回:
//   - corev1.ResourceRequirements: K8s 资源需求定义
func buildK8sResourceRequirements(cfg *ResourceConfig) corev1.ResourceRequirements {
	resources := corev1.ResourceRequirements{}

	requests := corev1.ResourceList{}
	limits := corev1.ResourceList{}

	if cfg.RequestsCPU != "" {
		if q, err := resource.ParseQuantity(cfg.RequestsCPU); err == nil {
			requests[corev1.ResourceCPU] = q
		} else {
			logger.L.Warnf("[K8s部署] 解析CPU请求量失败: value=%s, err=%v", cfg.RequestsCPU, err)
		}
	}
	if cfg.RequestsMemory != "" {
		if q, err := resource.ParseQuantity(cfg.RequestsMemory); err == nil {
			requests[corev1.ResourceMemory] = q
		} else {
			logger.L.Warnf("[K8s部署] 解析内存请求量失败: value=%s, err=%v", cfg.RequestsMemory, err)
		}
	}
	if cfg.LimitsCPU != "" {
		if q, err := resource.ParseQuantity(cfg.LimitsCPU); err == nil {
			limits[corev1.ResourceCPU] = q
		} else {
			logger.L.Warnf("[K8s部署] 解析CPU限制量失败: value=%s, err=%v", cfg.LimitsCPU, err)
		}
	}
	if cfg.LimitsMemory != "" {
		if q, err := resource.ParseQuantity(cfg.LimitsMemory); err == nil {
			limits[corev1.ResourceMemory] = q
		} else {
			logger.L.Warnf("[K8s部署] 解析内存限制量失败: value=%s, err=%v", cfg.LimitsMemory, err)
		}
	}

	if len(requests) > 0 {
		resources.Requests = requests
	}
	if len(limits) > 0 {
		resources.Limits = limits
	}

	return resources
}
