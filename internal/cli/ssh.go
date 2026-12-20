package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"realmctl/internal/api"
	"realmctl/internal/sshlink"
)

func (a *app) ssh(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	var dryRun, refresh bool
	version, parallel := "current", 1
	fs := flag.NewFlagSet("ssh", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var deps, metering, manage bool
	var group string
	switch args[0] {
	case "upgrade", "rollback":
		fs.BoolVar(&dryRun, "dry-run", false, "仅预览，不切换程序")
		fs.IntVar(&parallel, "parallel", 1, "首台验证通过后每批主机数")
		if args[0] == "upgrade" {
			fs.StringVar(&version, "version", "current", "current、latest 或正式版本号")
		}
	case "status":
		fs.BoolVar(&refresh, "refresh", false, "重新查询待确认的更新结果")
	default:
		fs.BoolVar(&deps, "deps", false, "在目标机安装缺少的系统依赖")
		fs.BoolVar(&metering, "meter", false, "开启目标端口计量")
		fs.StringVar(&group, "group", "", "为接入的主机分组")
		fs.BoolVar(&manage, "manage", false, "安装后管理规则")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return errors.New("用法：realmctl ssh list|allow|remove|jump|direct|check|install|upgrade|rollback|status [选项] [主机…]")
	}
	if deps && args[0] != "install" {
		return errors.New("--deps 仅可用于 ssh install")
	}
	hosts := fs.Args()
	if len(hosts) == 1 && hosts[0] == "-" {
		hosts = nil
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			line, _, _ := strings.Cut(scanner.Text(), "#")
			hosts = append(hosts, strings.Fields(line)...)
		}
		if err := scanner.Err(); err != nil {
			return err
		}
	}
	switch args[0] {
	case "allow", "remove":
		if err := sshlink.UpdateInventory(a.dataDir, hosts, args[0] == "remove"); err != nil {
			return err
		}
		fallthrough
	case "list":
		rows, err := sshlink.Inventory(a.dataDir)
		if err != nil {
			return err
		}
		if a.json {
			return printJSON(rows)
		}
		for _, h := range rows {
			fmt.Println(h)
		}
		return nil
	case "jump", "direct":
		clear := args[0] == "direct"
		if clear && len(hosts) != 1 || !clear && len(hosts) != 0 && len(hosts) != 2 {
			return errors.New("用法：realmctl ssh jump [目标机 前置机] 或 realmctl ssh direct 目标机")
		}
		var view sshlink.InventoryView
		if err := a.call(http.MethodGet, "/api/ssh", nil, &view); err != nil {
			return err
		}
		if view.Revision == "" {
			return errors.New("请先升级运行中的管理端")
		}
		if len(hosts) > 0 {
			via := ""
			if !clear {
				via = hosts[1]
			}
			in := map[string]any{"target": hosts[0], "via": via, "revision": view.Revision, "confirm": true}
			view = sshlink.InventoryView{}
			if err := a.call(http.MethodPut, "/api/ssh/jump", in, &view); err != nil {
				return err
			}
		}
		if a.json {
			return printJSON(view)
		}
		for _, target := range view.Hosts {
			if via := view.Jumps[target]; via != "" {
				fmt.Printf("管理端 → %s → %s\n", via, target)
			} else {
				fmt.Printf("%s  沿用 OpenSSH 配置\n", target)
			}
		}
		return nil
	case "check", "install":
		if len(hosts) == 0 {
			return errors.New("请指定 SSH 清单中的主机。用 - 从标准输入批量读取")
		}
		role := "read"
		if manage {
			role = "manage"
		}
		var job api.SSHJob
		payload := map[string]any{"hosts": hosts, "role": role, "group": group, "deps": deps, "metering": metering, "install": args[0] == "install"}
		if err := a.call(http.MethodPost, "/api/ssh/jobs", payload, &job); err != nil {
			return err
		}
		return a.waitSSH(job, false)
	case "status":
		if len(hosts) != 0 {
			return errors.New("用法：realmctl ssh status [--refresh]")
		}
		var out struct {
			Job *api.SSHJob `json:"job"`
		}
		if err := a.call(http.MethodGet, "/api/ssh/updates", nil, &out); err != nil {
			return err
		}
		if out.Job == nil {
			return errors.New("还没有已执行的升级或回滚任务")
		}
		if !refresh {
			return a.showSSH(*out.Job)
		}
		var job api.SSHJob
		if err := a.call(http.MethodPost, "/api/ssh/updates/"+out.Job.ID+"/refresh", map[string]bool{}, &job); err != nil {
			return err
		}
		return a.waitSSH(job, false)
	case "upgrade", "rollback":
		if len(hosts) == 0 {
			return errors.New("请指定 SSH 清单中的主机。用 - 从标准输入批量读取")
		}
		var job api.SSHJob
		payload := map[string]any{"action": args[0], "hosts": hosts, "version": version, "parallel": parallel}
		if err := a.call(http.MethodPost, "/api/ssh/updates", payload, &job); err != nil {
			return err
		}
		return a.waitSSH(job, !dryRun)
	default:
		return errors.New("用法：realmctl ssh list|allow|remove|jump|direct|check|install|upgrade|rollback|status [选项] [主机…]")
	}
}

func (a *app) showSSH(job api.SSHJob) error {
	if a.json {
		return printJSON(job)
	}
	for _, row := range job.Items {
		target := ""
		if row.To != "" {
			target = row.From + " → " + row.To + " " + row.Digest
		}
		fmt.Printf("%s  %s  %s  %s\n", row.Host, target, row.Stage, row.Error)
	}
	if job.Warning != "" {
		fmt.Fprintln(os.Stderr, job.Warning)
	}
	return nil
}

func (a *app) waitSSH(job api.SSHJob, apply bool) error {
	prev := map[string]string{}
	for {
		if job.Done {
			if apply && job.Preview && job.CanApply {
				if !a.json {
					_ = a.showSSH(job)
				}
				var next api.SSHJob
				if err := a.call(http.MethodPost, "/api/ssh/updates/"+job.ID, map[string]bool{"confirm": true}, &next); err != nil {
					return err
				}
				job, apply = next, false
				continue
			}
			if err := a.showSSH(job); err != nil {
				return err
			}
			for _, row := range job.Items {
				if row.Error != "" {
					return errors.New("部分 SSH 主机未完成，请检查对应结果")
				}
			}
			if job.Warning != "" {
				return errors.New(job.Warning)
			}
			return nil
		}
		if !a.json {
			for _, row := range job.Items {
				if prev[row.Host] != row.Stage {
					fmt.Printf("%s  %s  %s\n", row.Host, row.Stage, row.Error)
					prev[row.Host] = row.Stage
				}
			}
		}
		time.Sleep(600 * time.Millisecond)
		var next api.SSHJob
		if err := a.call(http.MethodGet, "/api/ssh/jobs/"+job.ID, nil, &next); err != nil {
			return err
		}
		job = next
	}
}
