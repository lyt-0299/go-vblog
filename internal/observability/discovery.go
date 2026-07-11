package observability

import (
	"fmt"
	"sort"

	"vblog-stage1-book-api/internal/cmdb"
)

// TargetGroup 使用 Prometheus HTTP/File SD 都能理解的结构。
type TargetGroup struct {
	Targets []string          `json:"targets"`
	Labels  map[string]string `json:"labels"`
}

// BuildHostTargetGroups 只消费 CMDB 已调和后的活动资产，不直接查询云厂商 API。
func BuildHostTargetGroups(hosts []cmdb.Host, exporterPort int) []TargetGroup {
	if exporterPort <= 0 {
		exporterPort = 9100
	}
	groups := make([]TargetGroup, 0, len(hosts))
	for _, host := range hosts {
		if host.Status != cmdb.HostStatusActive || host.PrivateIP == "" {
			continue
		}
		groups = append(groups, TargetGroup{Targets: []string{fmt.Sprintf("%s:%d", host.PrivateIP, exporterPort)}, Labels: map[string]string{"asset_id": fmt.Sprintf("%d", host.ID), "hostname": host.Hostname, "provider": host.Provider, "region": host.Region}})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Labels["asset_id"] < groups[j].Labels["asset_id"] })
	return groups
}
