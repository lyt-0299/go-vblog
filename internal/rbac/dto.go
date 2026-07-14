package rbac

type CreateRoleRequest struct {
	Code          string `json:"code" binding:"required,min=2,max=64"`
	Name          string `json:"name" binding:"required,min=2,max=64"`
	Description   string `json:"description" binding:"max=255"`
	PermissionIDs []uint `json:"permission_ids" binding:"max=100"`
}

type ReplaceRolePermissionsRequest struct {
	PermissionIDs []uint `json:"permission_ids" binding:"required,max=100"`
}

type ReplaceUserRolesRequest struct {
	RoleIDs []uint `json:"role_ids" binding:"required,max=100"`
}

type ReplaceRoleScopesRequest struct {
	Resource string   `json:"resource" binding:"required,max=64"`
	Values   []string `json:"values" binding:"required,max=100"`
}

type PermissionSetResponse struct {
	Codes []string `json:"codes"`
}

type DecisionResponse struct {
	Allowed    bool     `json:"allowed"`
	Permission string   `json:"permission"`
	Resource   string   `json:"resource,omitempty"`
	Scope      []string `json:"scope"`
}
