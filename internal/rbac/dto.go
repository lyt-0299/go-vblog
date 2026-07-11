package rbac

type CreateRoleRequest struct {
	Code          string `json:"code" binding:"required,min=2,max=64"`
	Name          string `json:"name" binding:"required,min=2,max=64"`
	Description   string `json:"description" binding:"max=255"`
	PermissionIDs []uint `json:"permission_ids"`
}

type ReplaceRolePermissionsRequest struct {
	PermissionIDs []uint `json:"permission_ids" binding:"required"`
}

type ReplaceUserRolesRequest struct {
	RoleIDs []uint `json:"role_ids" binding:"required"`
}

type PermissionSetResponse struct {
	Codes []string `json:"codes"`
}
