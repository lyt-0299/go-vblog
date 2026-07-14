package rbac

import "strings"

// KubernetesAuthorizationAttributes 是平台权限码对应的 Kubernetes 授权属性。
// 第十四阶段会把这些字段转换成 authorization.k8s.io/v1 的 ResourceAttributes。
type KubernetesAuthorizationAttributes struct {
	APIGroup    string
	Resource    string
	Subresource string
	Verb        string
	Namespaced  bool
	Sensitive   bool
}

// RBACResource 返回 Kubernetes Role 规则使用的资源写法，例如 pods/log。
func (a KubernetesAuthorizationAttributes) RBACResource() string {
	if a.Subresource == "" {
		return a.Resource
	}
	return a.Resource + "/" + a.Subresource
}

type KubernetesPermissionSpec struct {
	Permission string
	Attributes KubernetesAuthorizationAttributes
}

var kubernetesPermissionSpecs = []KubernetesPermissionSpec{
	{Permission: PermissionK8sNamespaceList, Attributes: KubernetesAuthorizationAttributes{Resource: "namespaces", Verb: "list"}},
	{Permission: PermissionK8sPodList, Attributes: KubernetesAuthorizationAttributes{Resource: "pods", Verb: "list", Namespaced: true}},
	{Permission: PermissionK8sPodLog, Attributes: KubernetesAuthorizationAttributes{Resource: "pods", Subresource: "log", Verb: "get", Namespaced: true, Sensitive: true}},
	{Permission: PermissionK8sPodExec, Attributes: KubernetesAuthorizationAttributes{Resource: "pods", Subresource: "exec", Verb: "create", Namespaced: true, Sensitive: true}},
	{Permission: PermissionK8sDeploymentList, Attributes: KubernetesAuthorizationAttributes{APIGroup: "apps", Resource: "deployments", Verb: "list", Namespaced: true}},
	// 平台接口表达“局部改镜像”，所以权限码沿用 patch；Runner 实际执行带
	// resourceVersion 的 Get + Update，因此 ServiceAccount 需要 update verb。
	{Permission: PermissionK8sDeploymentPatch, Attributes: KubernetesAuthorizationAttributes{APIGroup: "apps", Resource: "deployments", Verb: "update", Namespaced: true, Sensitive: true}},
	{Permission: PermissionK8sDeploymentScale, Attributes: KubernetesAuthorizationAttributes{APIGroup: "apps", Resource: "deployments", Subresource: "scale", Verb: "update", Namespaced: true, Sensitive: true}},
	{Permission: PermissionK8sSecretGet, Attributes: KubernetesAuthorizationAttributes{Resource: "secrets", Verb: "get", Namespaced: true, Sensitive: true}},
}

// KubernetesPermissionSpecs 返回副本，调用方不能改写包内权限注册表。
func KubernetesPermissionSpecs() []KubernetesPermissionSpec {
	return append([]KubernetesPermissionSpec(nil), kubernetesPermissionSpecs...)
}

// KubernetesAttributesFor 把平台权限码翻译为一次 API Server 授权检查所需的稳定属性。
// namespace、name 和 cluster 来自当前业务资源与数据范围，不能写死在全局注册表中。
func KubernetesAttributesFor(permission string) (KubernetesAuthorizationAttributes, bool) {
	permission = strings.TrimSpace(strings.ToLower(permission))
	for _, spec := range kubernetesPermissionSpecs {
		if spec.Permission == permission {
			return spec.Attributes, true
		}
	}
	return KubernetesAuthorizationAttributes{}, false
}
