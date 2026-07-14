package rbac

import (
	"reflect"
	"strings"
	"testing"
)

func TestKubernetesAttributesFor(t *testing.T) {
	tests := []struct {
		permission string
		want       KubernetesAuthorizationAttributes
	}{
		{PermissionK8sNamespaceList, KubernetesAuthorizationAttributes{Resource: "namespaces", Verb: "list"}},
		{PermissionK8sPodList, KubernetesAuthorizationAttributes{Resource: "pods", Verb: "list", Namespaced: true}},
		{PermissionK8sPodLog, KubernetesAuthorizationAttributes{Resource: "pods", Subresource: "log", Verb: "get", Namespaced: true, Sensitive: true}},
		{PermissionK8sPodExec, KubernetesAuthorizationAttributes{Resource: "pods", Subresource: "exec", Verb: "create", Namespaced: true, Sensitive: true}},
		{PermissionK8sDeploymentList, KubernetesAuthorizationAttributes{APIGroup: "apps", Resource: "deployments", Verb: "list", Namespaced: true}},
		{PermissionK8sDeploymentPatch, KubernetesAuthorizationAttributes{APIGroup: "apps", Resource: "deployments", Verb: "update", Namespaced: true, Sensitive: true}},
		{PermissionK8sDeploymentScale, KubernetesAuthorizationAttributes{APIGroup: "apps", Resource: "deployments", Subresource: "scale", Verb: "update", Namespaced: true, Sensitive: true}},
		{PermissionK8sSecretGet, KubernetesAuthorizationAttributes{Resource: "secrets", Verb: "get", Namespaced: true, Sensitive: true}},
	}

	for _, tt := range tests {
		t.Run(tt.permission, func(t *testing.T) {
			// 入参允许外层 HTTP 带来的空白和大小写，注册表始终保存规范形式。
			attributes, ok := KubernetesAttributesFor("  " + strings.ToUpper(tt.permission) + "  ")
			if !ok {
				t.Fatal("registered Kubernetes permission was not found")
			}
			if !reflect.DeepEqual(attributes, tt.want) {
				t.Fatalf("attributes=%#v want=%#v", attributes, tt.want)
			}

			wantResource := tt.want.Resource
			if tt.want.Subresource != "" {
				wantResource += "/" + tt.want.Subresource
			}
			if got := attributes.RBACResource(); got != wantResource {
				t.Fatalf("RBACResource()=%q want=%q", got, wantResource)
			}
		})
	}

	if _, ok := KubernetesAttributesFor("k8s:write"); ok {
		t.Fatal("unknown broad permission must fail closed")
	}
}

func TestKubernetesPermissionRegistryIsConsistent(t *testing.T) {
	seeded := make(map[string]struct{})
	for _, permission := range DefaultPermissions() {
		if _, exists := seeded[permission.Code]; exists {
			t.Fatalf("duplicate default permission %q", permission.Code)
		}
		seeded[permission.Code] = struct{}{}
	}

	mapped := make(map[string]struct{})
	for _, spec := range KubernetesPermissionSpecs() {
		if _, exists := mapped[spec.Permission]; exists {
			t.Fatalf("duplicate Kubernetes mapping %q", spec.Permission)
		}
		mapped[spec.Permission] = struct{}{}
		if _, ok := seeded[spec.Permission]; !ok {
			t.Errorf("Kubernetes permission %q is mapped but not seeded", spec.Permission)
		}
	}

	// 反向校验：每一个以 k8s: 开头的 Seed 也必须有翻译规则。
	for code := range seeded {
		if strings.HasPrefix(code, "k8s:") {
			if _, ok := mapped[code]; !ok {
				t.Errorf("seeded Kubernetes permission %q has no authorization mapping", code)
			}
		}
	}
}

func TestKubernetesPermissionSpecsReturnsSliceCopy(t *testing.T) {
	first := KubernetesPermissionSpecs()
	first[0].Permission = "corrupted"

	second := KubernetesPermissionSpecs()
	if second[0].Permission == "corrupted" {
		t.Fatal("caller mutated the package registry")
	}
}
