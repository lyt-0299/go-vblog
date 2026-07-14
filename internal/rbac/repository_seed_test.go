package rbac

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSeedReplacesDeprecatedBroadPermissions(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:rbac-seed?mode=memory&cache=shared"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Role{}, &Permission{}, &UserRole{}, &RolePermission{}, &RoleScope{}); err != nil {
		t.Fatal(err)
	}
	admin := Role{Code: "admin", Name: "管理员"}
	legacy := Permission{Code: "job:run", Name: "旧任务权限"}
	legacyKubeRead := Permission{Code: "k8s:read", Name: "旧 Kubernetes 读权限"}
	legacyKubeWrite := Permission{Code: "k8s:write", Name: "旧 Kubernetes 写权限"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&legacyKubeRead).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&legacyKubeWrite).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&RolePermission{RoleID: admin.ID, PermissionID: legacy.ID}).Error; err != nil {
		t.Fatal(err)
	}

	repo := NewGormRepository(db)
	roles := []Role{
		{Code: "admin", Name: "平台管理员"},
		{Code: "viewer", Name: "只读用户"},
	}
	if err := repo.Seed(context.Background(), DefaultPermissions(), roles); err != nil {
		t.Fatal(err)
	}
	var legacyCount, bindingCount int64
	if err := db.Model(&Permission{}).Where("code IN ?", []string{"job:run", "k8s:read", "k8s:write"}).Count(&legacyCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&RolePermission{}).Where("permission_id = ?", legacy.ID).Count(&bindingCount).Error; err != nil {
		t.Fatal(err)
	}
	var newCount int64
	if err := db.Model(&Permission{}).Where("code IN ?", []string{
		PermissionJobRead, PermissionJobSubmit, PermissionK8sDeploymentList, PermissionK8sDeploymentPatch,
	}).Count(&newCount).Error; err != nil {
		t.Fatal(err)
	}
	if legacyCount != 0 || bindingCount != 0 || newCount != 4 {
		t.Fatalf("legacy=%d bindings=%d new=%d", legacyCount, bindingCount, newCount)
	}
}
