package application

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type NodeKind string

const (
	KindApplication NodeKind = "application"
	KindService     NodeKind = "service"
)

var (
	ErrDuplicateNode = errors.New("duplicate application tree node")
	ErrParentMissing = errors.New("application tree parent missing")
	ErrCycle         = errors.New("application tree contains cycle")
)

// Node 是应用中心保存的扁平关系；Code 是稳定身份，Name 是可修改的展示名称。
type Node struct {
	Code       string
	Name       string
	Kind       NodeKind
	ParentCode string
}

// TreeNode 是给 API/前端树组件使用的只读结构。
type TreeNode struct {
	Code     string
	Name     string
	Kind     NodeKind
	Children []*TreeNode
}

// BuildTree 把 Repository 查出的扁平节点组装成森林，并拒绝重复、孤儿和环。
func BuildTree(items []Node) ([]*TreeNode, error) {
	nodes := make(map[string]*TreeNode, len(items))
	parents := make(map[string]string, len(items))

	for _, item := range items {
		item.Code = strings.TrimSpace(item.Code)
		item.Name = strings.TrimSpace(item.Name)
		item.ParentCode = strings.TrimSpace(item.ParentCode)
		if item.Code == "" || item.Name == "" || (item.Kind != KindApplication && item.Kind != KindService) {
			return nil, fmt.Errorf("invalid application tree node %q", item.Code)
		}
		if _, exists := nodes[item.Code]; exists {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateNode, item.Code)
		}
		nodes[item.Code] = &TreeNode{Code: item.Code, Name: item.Name, Kind: item.Kind}
		parents[item.Code] = item.ParentCode
	}

	for code := range nodes {
		if err := validateParentChain(code, parents); err != nil {
			return nil, err
		}
	}

	roots := make([]*TreeNode, 0)
	for code, node := range nodes {
		parentCode := parents[code]
		if parentCode == "" {
			roots = append(roots, node)
			continue
		}
		parent, exists := nodes[parentCode]
		if !exists {
			return nil, fmt.Errorf("%w: node=%s parent=%s", ErrParentMissing, code, parentCode)
		}
		if node.Kind == KindApplication || parent.Kind != KindApplication {
			return nil, fmt.Errorf("invalid relation: %s(%s) -> %s(%s)", parent.Code, parent.Kind, node.Code, node.Kind)
		}
		parent.Children = append(parent.Children, node)
	}

	sortTree(roots)
	return roots, nil
}

func validateParentChain(start string, parents map[string]string) error {
	seen := map[string]struct{}{}
	for current := start; current != ""; current = parents[current] {
		if _, exists := seen[current]; exists {
			return fmt.Errorf("%w: start=%s at=%s", ErrCycle, start, current)
		}
		seen[current] = struct{}{}
	}
	return nil
}

func sortTree(nodes []*TreeNode) {
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Code < nodes[j].Code })
	for _, node := range nodes {
		sortTree(node.Children)
	}
}
