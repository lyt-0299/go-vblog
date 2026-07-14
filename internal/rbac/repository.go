package rbac

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrRoleNotFound       = errors.New("role not found")
	ErrRoleCodeDuplicated = errors.New("role code already exists")
)

type Repository interface {
	PermissionCodes(context.Context, uint) ([]string, error)
	ScopeValues(context.Context, uint, string) ([]string, error)
	UserExists(context.Context, uint) (bool, error)
	MissingRoleIDs(context.Context, []uint) ([]uint, error)
	MissingPermissionIDs(context.Context, []uint) ([]uint, error)
	ListRoles(context.Context) ([]Role, error)
	ListPermissions(context.Context) ([]Permission, error)
	CreateRole(context.Context, *Role, []uint) error
	ReplaceRolePermissions(context.Context, uint, []uint) error
	ReplaceRoleScopes(context.Context, uint, string, []string) error
	ReplaceUserRoles(context.Context, uint, []uint) error
	Seed(context.Context, []Permission, []Role) error
	BootstrapFirstAdmin(context.Context) error
}

func (r *GormRepository) ScopeValues(ctx context.Context, userID uint, resource string) ([]string, error) {
	var values []string
	// [第三方包 GORM] 从用户角色联到 role_scopes；Distinct 避免多个角色重复授予同一范围。
	err := r.db.WithContext(ctx).
		Table("role_scopes AS rs").
		Distinct("rs.value").
		Joins("JOIN user_roles ur ON ur.role_id = rs.role_id").
		Where("ur.user_id = ? AND rs.resource = ?", userID, resource).
		Order("rs.value ASC").
		Pluck("rs.value", &values).
		Error
	return values, err
}

type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

func (r *GormRepository) UserExists(ctx context.Context, userID uint) (bool, error) {
	var count int64
	// users 属于前置阶段的表；这里只确认 user_roles 的目标 ID 存在，不读取密码等用户数据。
	err := r.db.WithContext(ctx).Table("users").Where("id = ?", userID).Count(&count).Error
	return count > 0, err
}

func (r *GormRepository) MissingRoleIDs(ctx context.Context, roleIDs []uint) ([]uint, error) {
	return missingModelIDs(r.db.WithContext(ctx), &Role{}, roleIDs)
}

func (r *GormRepository) MissingPermissionIDs(ctx context.Context, permissionIDs []uint) ([]uint, error) {
	return missingModelIDs(r.db.WithContext(ctx), &Permission{}, permissionIDs)
}

func (r *GormRepository) PermissionCodes(ctx context.Context, userID uint) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).Table("permissions AS p").
		Distinct("p.code").
		Joins("JOIN role_permissions rp ON rp.permission_id = p.id").
		Joins("JOIN user_roles ur ON ur.role_id = rp.role_id").
		Where("ur.user_id = ?", userID).
		Order("p.code ASC").
		Pluck("p.code", &codes).Error
	return codes, err
}

func (r *GormRepository) ListRoles(ctx context.Context) ([]Role, error) {
	var items []Role
	err := r.db.WithContext(ctx).Preload("Permissions", func(db *gorm.DB) *gorm.DB {
		return db.Order("permissions.code ASC")
	}).Order("code ASC").Find(&items).Error
	return items, err
}

func (r *GormRepository) ListPermissions(ctx context.Context) ([]Permission, error) {
	var items []Permission
	err := r.db.WithContext(ctx).Order("code ASC").Find(&items).Error
	return items, err
}

func (r *GormRepository) CreateRole(ctx context.Context, role *Role, permissionIDs []uint) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(role).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrRoleCodeDuplicated
			}
			return err
		}
		return replaceRolePermissions(tx, role.ID, permissionIDs)
	})
	return err
}

func (r *GormRepository) ReplaceRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&Role{}).Where("id = ?", roleID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrRoleNotFound
		}
		return replaceRolePermissions(tx, roleID, permissionIDs)
	})
}

func (r *GormRepository) ReplaceRoleScopes(ctx context.Context, roleID uint, resource string, values []string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		// 先确认角色存在，避免给不存在的 role_id 写入孤儿范围。
		if err := tx.Model(&Role{}).Where("id = ?", roleID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrRoleNotFound
		}
		if err := tx.Where("role_id = ? AND resource = ?", roleID, resource).Delete(&RoleScope{}).Error; err != nil {
			return err
		}
		for _, value := range values {
			// values 已由 Service 清洗去重；事务保证旧范围删除和新范围插入一起提交。
			if err := tx.Create(&RoleScope{RoleID: roleID, Resource: resource, Value: value}).Error; err != nil {
				return fmt.Errorf("bind scope %s=%s: %w", resource, value, err)
			}
		}
		return nil
	})
}

func replaceRolePermissions(tx *gorm.DB, roleID uint, permissionIDs []uint) error {
	if err := tx.Where("role_id = ?", roleID).Delete(&RolePermission{}).Error; err != nil {
		return err
	}
	for _, permissionID := range uniqueIDs(permissionIDs) {
		if err := tx.Create(&RolePermission{RoleID: roleID, PermissionID: permissionID}).Error; err != nil {
			return fmt.Errorf("bind permission %d: %w", permissionID, err)
		}
	}
	return nil
}

func (r *GormRepository) ReplaceUserRoles(ctx context.Context, userID uint, roleIDs []uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&UserRole{}).Error; err != nil {
			return err
		}
		for _, roleID := range uniqueIDs(roleIDs) {
			if err := tx.Create(&UserRole{UserID: userID, RoleID: roleID}).Error; err != nil {
				return fmt.Errorf("bind role %d: %w", roleID, err)
			}
		}
		return nil
	})
}

func (r *GormRepository) Seed(ctx context.Context, permissions []Permission, roles []Role) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 递进分支把含混权限拆成资源 + 动作；升级旧课堂数据库时同时移除旧绑定。
		if err := deletePermissionCodes(tx, []string{"job:run", "k8s:read", "k8s:write"}); err != nil {
			return err
		}
		for i := range permissions {
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "code"}}, DoUpdates: clause.AssignmentColumns([]string{"name", "description"})}).Create(&permissions[i]).Error; err != nil {
				return err
			}
		}
		for i := range roles {
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "code"}}, DoUpdates: clause.AssignmentColumns([]string{"name", "description"})}).Create(&roles[i]).Error; err != nil {
				return err
			}
		}
		var admin Role
		if err := tx.Where("code = ?", "admin").First(&admin).Error; err != nil {
			return err
		}
		var ids []uint
		if err := tx.Model(&Permission{}).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if err := replaceRolePermissions(tx, admin.ID, ids); err != nil {
			return err
		}
		// admin 的通配范围让课程初始管理员能访问所有环境和集群；普通角色必须显式绑定。
		for _, resource := range []string{"environment", "cluster"} {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&RoleScope{
				RoleID: admin.ID, Resource: resource, Value: "*",
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func deletePermissionCodes(tx *gorm.DB, codes []string) error {
	var ids []uint
	if err := tx.Model(&Permission{}).Where("code IN ?", codes).Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("find deprecated permissions: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Where("permission_id IN ?", ids).Delete(&RolePermission{}).Error; err != nil {
		return fmt.Errorf("delete deprecated permission bindings: %w", err)
	}
	if err := tx.Where("id IN ?", ids).Delete(&Permission{}).Error; err != nil {
		return fmt.Errorf("delete deprecated permissions: %w", err)
	}
	return nil
}

func (r *GormRepository) BootstrapFirstAdmin(ctx context.Context) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var bindings int64
		if err := tx.Model(&UserRole{}).Count(&bindings).Error; err != nil || bindings > 0 {
			return err
		}
		var userID uint
		if err := tx.Table("users").Select("id").Order("id ASC").Limit(1).Scan(&userID).Error; err != nil || userID == 0 {
			return err
		}
		var role Role
		if err := tx.Where("code = ?", "admin").First(&role).Error; err != nil {
			return err
		}
		return tx.Create(&UserRole{UserID: userID, RoleID: role.ID}).Error
	})
}

func uniqueIDs(values []uint) []uint {
	seen := make(map[uint]struct{}, len(values))
	items := make([]uint, 0, len(values))
	for _, value := range values {
		if value == 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		items = append(items, value)
	}
	return items
}

func missingModelIDs(db *gorm.DB, model any, values []uint) ([]uint, error) {
	values = uniqueIDs(values)
	if len(values) == 0 {
		return []uint{}, nil
	}

	var existing []uint
	if err := db.Model(model).Where("id IN ?", values).Pluck("id", &existing).Error; err != nil {
		return nil, err
	}
	existingSet := make(map[uint]struct{}, len(existing))
	for _, id := range existing {
		existingSet[id] = struct{}{}
	}

	missing := make([]uint, 0)
	for _, id := range values {
		if _, ok := existingSet[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing, nil
}
