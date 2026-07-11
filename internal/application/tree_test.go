package application

import (
	"errors"
	"testing"
)

func TestBuildTree(t *testing.T) {
	tree, err := BuildTree([]Node{
		{Code: "svc-api", Name: "API", Kind: KindService, ParentCode: "app-vblog"},
		{Code: "app-vblog", Name: "Vblog", Kind: KindApplication},
		{Code: "svc-worker", Name: "Worker", Kind: KindService, ParentCode: "app-vblog"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 1 || tree[0].Code != "app-vblog" || len(tree[0].Children) != 2 {
		t.Fatalf("unexpected tree: %#v", tree)
	}
	if tree[0].Children[0].Code != "svc-api" {
		t.Fatalf("children are not stable-sorted: %#v", tree[0].Children)
	}
}

func TestBuildTreeRejectsBrokenRelations(t *testing.T) {
	tests := []struct {
		name  string
		items []Node
		want  error
	}{
		{
			name:  "missing parent",
			items: []Node{{Code: "svc-api", Name: "API", Kind: KindService, ParentCode: "missing"}},
			want:  ErrParentMissing,
		},
		{
			name: "cycle",
			items: []Node{
				{Code: "app-a", Name: "A", Kind: KindApplication, ParentCode: "app-b"},
				{Code: "app-b", Name: "B", Kind: KindApplication, ParentCode: "app-a"},
			},
			want: ErrCycle,
		},
		{
			name: "duplicate",
			items: []Node{
				{Code: "app-a", Name: "A", Kind: KindApplication},
				{Code: "app-a", Name: "A2", Kind: KindApplication},
			},
			want: ErrDuplicateNode,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildTree(tt.items)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}
