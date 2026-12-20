package cli

import (
	"errors"
	"fmt"

	"realmctl/internal/storage"
)

func (a *app) storage(args []string) error {
	if len(args) != 0 {
		return errors.New("用法：realmctl storage [--json]")
	}
	r := storage.Inspect(a.dataDir)
	if a.json {
		return printJSON(r)
	}
	fmt.Println("数据目录", a.dataDir)
	if r.FreeBytes != nil {
		fmt.Printf("磁盘可用   %.2f GiB\n", float64(*r.FreeBytes)/(1<<30))
	}
	mb := func(n int64) float64 { return float64(n) / (1 << 20) }
	fmt.Printf("运行日志   %.2f / %.0f MiB\n", mb(r.LogBytes), mb(r.LogLimit))
	fmt.Printf("应用审计   %.2f / 约 %.0f MiB\n", mb(r.AuditBytes), mb(2*r.AuditRotation))
	fmt.Printf("流量记录   %.2f / %.0f MiB（至多 %d 个记录日、%d 个记录月及累计值）\n",
		mb(r.TrafficBytes), mb(r.TrafficLimit), r.TrafficDays, r.TrafficMonths)
	fmt.Printf("配置历史   %.2f MiB（%d 份）\n", mb(r.HistoryBytes), r.HistoryCount)
	fmt.Printf("配置与告警 %.2f MiB\n", mb(r.StateBytes))
	fmt.Printf("线路资料   %.2f MiB\n", mb(r.CatalogBytes))
	fmt.Printf("申请与回执 %.2f MiB（%d 份）\n", mb(r.WorkflowBytes), r.WorkflowCount)
	fmt.Printf("健康历史   %.2f MiB\n暂存文件   %.2f MiB\n", mb(r.HealthBytes), mb(r.CacheBytes))
	if r.TrafficOversize {
		fmt.Println("原流量文件超过新写入上限，请在恢复计量前备份和核对。")
	}
	if r.LegacyBytes > 0 {
		fmt.Printf("旧版大日志 %.2f MiB，单独保留，请核对后自行归档。\n", mb(r.LegacyBytes))
	}
	if r.LegacyConflict {
		fmt.Println("同名 .legacy 归档已存在，相关日志暂停写入。请先将旧档移到安全位置。")
	}
	if r.Warning != "" {
		fmt.Println(r.Warning)
	}
	if r.Incomplete {
		fmt.Println("部分文件状态不可读，统计可能不完整")
	}
	return nil
}
