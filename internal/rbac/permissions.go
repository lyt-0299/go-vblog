package rbac

const (
	PermissionRBACRoleList   = "rbac:role:list"
	PermissionRBACRoleCreate = "rbac:role:create"
	PermissionRBACRoleGrant  = "rbac:role:grant"
	PermissionRBACUserGrant  = "rbac:user:grant"

	PermissionCMDBHostList   = "cmdb:host:list"
	PermissionCMDBHostWrite  = "cmdb:host:write"
	PermissionAuditEventList = "audit:event:list"
	PermissionJobRead        = "job:read"
	PermissionJobSubmit      = "job:submit"

	// Kubernetes 权限按资源和动作拆分，避免一个 k8s:write 同时放开扩缩容、终端和 Secret。
	PermissionK8sNamespaceList   = "k8s:namespace:list"
	PermissionK8sPodList         = "k8s:pod:list"
	PermissionK8sPodLog          = "k8s:pod:log"
	PermissionK8sPodExec         = "k8s:pod:exec"
	PermissionK8sDeploymentList  = "k8s:deployment:list"
	PermissionK8sDeploymentPatch = "k8s:deployment:patch"
	PermissionK8sDeploymentScale = "k8s:deployment:scale"
	PermissionK8sSecretGet       = "k8s:secret:get"

	PermissionReleaseRead    = "release:read"
	PermissionReleaseApply   = "release:apply"
	PermissionReleaseApprove = "release:approve"

	PermissionObservabilityRead = "observability:read"
)

// DefaultPermissions 每次都返回新的切片和模型值。
// GORM Create 会回填 ID；如果复用包级切片，第一次迁移产生的 ID 可能污染后续测试或第二个数据库。
func DefaultPermissions() []Permission {
	return []Permission{
		{Code: PermissionRBACRoleList, Name: "查看角色"},
		{Code: PermissionRBACRoleCreate, Name: "创建角色"},
		{Code: PermissionRBACRoleGrant, Name: "分配权限"},
		{Code: PermissionRBACUserGrant, Name: "绑定用户角色"},
		{Code: PermissionCMDBHostList, Name: "查看资产"},
		{Code: PermissionCMDBHostWrite, Name: "维护资产"},
		{Code: PermissionAuditEventList, Name: "查看审计"},
		{Code: PermissionJobRead, Name: "查看异步任务"},
		{Code: PermissionJobSubmit, Name: "提交异步任务"},
		{Code: PermissionK8sNamespaceList, Name: "查看 Kubernetes 命名空间"},
		{Code: PermissionK8sPodList, Name: "查看 Kubernetes Pod"},
		{Code: PermissionK8sPodLog, Name: "读取 Kubernetes Pod 日志"},
		{Code: PermissionK8sPodExec, Name: "进入 Kubernetes Pod 终端"},
		{Code: PermissionK8sDeploymentList, Name: "查看 Kubernetes Deployment"},
		{Code: PermissionK8sDeploymentPatch, Name: "修改 Kubernetes Deployment"},
		{Code: PermissionK8sDeploymentScale, Name: "扩缩容 Kubernetes Deployment"},
		{Code: PermissionK8sSecretGet, Name: "读取 Kubernetes Secret"},
		{Code: PermissionReleaseRead, Name: "查看发布"},
		{Code: PermissionReleaseApply, Name: "申请发布"},
		{Code: PermissionReleaseApprove, Name: "审批发布"},
		{Code: PermissionObservabilityRead, Name: "查看运行概览"},
	}
}
