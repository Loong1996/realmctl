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

	"realmctl/internal/sshlink"
)

func (a *app) ssh(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	fs := flag.NewFlagSet("ssh", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	deps := fs.Bool("deps", false, "在目标机安装缺少的系统依赖")
	metering := fs.Bool("meter", false, "开启目标端口计量")
	group := fs.String("group", "", "为接入的主机分组")
	manage := fs.Bool("manage", false, "安装后管理规则")
	if err := fs.Parse(args[1:]); err != nil {
		return errors.New("用法：realmctl ssh list|allow|remove|check|install [--manage] [--meter] [--deps] 主机…")
	}
	if *deps && args[0] != "install" {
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
	case "check", "install":
		if len(hosts) == 0 {
			return errors.New("请指定 SSH 清单中的主机。用 - 从标准输入批量读取")
		}
		role := "read"
		if *manage {
			role = "manage"
		}
		var job struct {
			ID    string `json:"id"`
			Done  bool   `json:"done"`
			Items []struct {
				Host   string `json:"host"`
				Stage  string `json:"stage"`
				Error  string `json:"error,omitempty"`
				Server string `json:"server,omitempty"`
			} `json:"items"`
		}
		payload := map[string]any{"hosts": hosts, "role": role, "group": *group, "deps": *deps, "metering": *metering, "install": args[0] == "install"}
		if err := a.call(http.MethodPost, "/api/ssh/jobs", payload, &job); err != nil {
			return err
		}
		prev := map[string]string{}
		for {
			failed := false
			for _, i := range job.Items {
				if i.Error != "" {
					failed = true
				}
				if !a.json && prev[i.Host] != i.Stage {
					fmt.Printf("%s  %s  %s\n", i.Host, i.Stage, i.Error)
					prev[i.Host] = i.Stage
				}
			}
			if job.Done {
				if a.json {
					if err := printJSON(job); err != nil {
						return err
					}
				}
				if failed {
					return errors.New("部分 SSH 主机未完成，请检查对应结果")
				}
				return nil
			}
			time.Sleep(600 * time.Millisecond)
			if err := a.call(http.MethodGet, "/api/ssh/jobs/"+job.ID, nil, &job); err != nil {
				return err
			}
		}
	default:
		return errors.New("用法：realmctl ssh list|allow|remove|check|install [--manage] [--meter] [--deps] 主机…")
	}
}
