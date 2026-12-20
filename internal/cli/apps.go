package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"realmctl/internal/integration"
)

const appsUsage = `realmctl app list | audit [应用ID] | pending
realmctl app grant 名称 [--server local] [--scope servers:read,rules:read] [--rules ID,ID] [--write ID,ID] [--ttl 720h | --permanent] [--key-out 文件]
realmctl app grant 名称 --kind oauth --redirect https://example.org/callback [--subject 账号ID] [--tenant 租户]
realmctl app grant 名称 --kind connector --connector-url https://example.org/poll
realmctl app grant 名称 --grants 授权列表.json
realmctl app update 应用ID [--grants 授权列表.json] [--ttl 720h | --permanent]
realmctl app rotate 应用ID [--key-out 文件]
realmctl app webhook 应用ID --url https://example.org/hook [--events server.offline,server.online] [--key-out 文件]
realmctl app unhook | test | retry | disconnect | pause | resume | revoke 应用ID
realmctl app approve | deny 授权码
有效期默认 720h，--ttl permanent 等同于 --permanent。永久应用仍可暂停、轮换或撤销。`

func splitValues(raw string) []string {
	if raw == "" {
		return nil
	}
	values := strings.Split(raw, ",")
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
	return values
}

func (a *app) apps(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	verb := args[0]
	path := "/api/apps"
	switch verb {
	case "help", "-h", "--help":
		fmt.Println(appsUsage)
		return nil
	case "list", "pending", "audit":
		if len(args) > 1 && (verb != "audit" || len(args) != 2 || !integration.ObjectID.MatchString(args[1])) {
			return errors.New(appsUsage)
		}
		if verb == "pending" {
			path = "/api/authorizations"
		}
		if verb == "audit" {
			path += "/audit"
			if len(args) == 2 {
				path += "?app_id=" + args[1]
			}
		}
		var out json.RawMessage
		if err := a.call(http.MethodGet, path, nil, &out); err != nil {
			return err
		}
		if a.json || verb != "list" {
			return printJSON(out)
		}
		var result struct {
			Items  []integration.Application
			Origin string
		}
		if err := json.Unmarshal(out, &result); err != nil {
			return err
		}
		fmt.Println("接入地址", result.Origin+"/api/v1")
		for _, row := range result.Items {
			state := ""
			if row.Paused {
				state = "  已暂停"
			}
			lifetime := "到期 " + row.Expires.Local().Format("2006-01-02 15:04")
			if row.Permanent {
				lifetime = "永久有效"
			}
			fmt.Printf("%s  %s  %s  %d 台  %s%s\n", row.ID, row.Name, row.Kind, len(row.Grants), lifetime, state)
		}
		if len(result.Items) == 0 {
			fmt.Println("没有已授权应用。使用 realmctl app grant 创建。")
		}
		return nil
	case "approve", "deny":
		if len(args) != 2 {
			return errors.New(appsUsage)
		}
		var result map[string]any
		err := a.call("POST", "/api/authorizations/"+verb, map[string]string{"code": args[1]}, &result)
		if err != nil {
			return err
		}
		return printJSON(result)
	}
	if len(args) < 2 {
		return errors.New(appsUsage)
	}
	target := args[1]
	if verb != "grant" {
		if !integration.ObjectID.MatchString(target) {
			return errors.New("请指定 app list 中的完整应用 ID")
		}
		path += "/" + target
	}
	fs := flag.NewFlagSet("app", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var out, kind, redirect, subject, tenant, relay, servers, scope, rules, write, grants, hook, events string
	var ttl string
	var permanent bool
	switch verb {
	case "grant", "update":
		if verb == "grant" {
			fs.StringVar(&kind, "kind", "service", "")
			fs.StringVar(&redirect, "redirect", "", "")
			fs.StringVar(&subject, "subject", "", "")
			fs.StringVar(&tenant, "tenant", "", "")
			fs.StringVar(&relay, "connector-url", "", "")
			fs.StringVar(&servers, "server", "local", "")
			fs.StringVar(&scope, "scope", "servers:read,rules:read", "")
			fs.StringVar(&rules, "rules", "", "")
			fs.StringVar(&write, "write", "", "")
		}
		fs.StringVar(&grants, "grants", "", "")
		fs.StringVar(&ttl, "ttl", "", "")
		fs.BoolVar(&permanent, "permanent", false, "")
	case "webhook":
		fs.StringVar(&hook, "url", "", "")
		fs.StringVar(&events, "events", "server.offline,server.online", "")
	case "unhook", "revoke", "rotate", "test", "retry", "disconnect", "pause", "resume":
	default:
		return errors.New(appsUsage)
	}
	if verb == "grant" || verb == "rotate" || verb == "webhook" {
		fs.StringVar(&out, "key-out", "", "")
	}
	if err := fs.Parse(args[2:]); err != nil || fs.NArg() != 0 {
		return errors.New(appsUsage)
	}
	var invalidFlag string
	fs.Visit(func(f *flag.Flag) {
		if strings.TrimSpace(f.Value.String()) == "" {
			invalidFlag = f.Name
		}
	})
	if invalidFlag != "" {
		return fmt.Errorf("--%s 需要非空的有效值", invalidFlag)
	}
	method := "POST"
	var input any
	switch verb {
	case "grant", "update":
		var reg integration.Registration
		if verb == "update" {
			var listed struct{ Items []integration.Application }
			if err := a.call("GET", "/api/apps", nil, &listed); err != nil {
				return err
			}
			for _, app := range listed.Items {
				if app.ID == target {
					reg = app.Registration
				}
			}
			if reg.Name == "" {
				return errors.New("应用不存在")
			}
			if grants == "" && ttl == "" && !permanent {
				return errors.New("请指定 --grants、--ttl 或 --permanent")
			}
			method = "PUT"
		} else {
			reg = integration.Registration{Name: target, Kind: kind, Tenant: tenant, Subject: subject, Redirect: redirect, Relay: relay}
		}
		if err := setAppLifetime(&reg, ttl, permanent, verb == "grant", time.Now().UTC()); err != nil {
			return err
		}
		if grants != "" {
			if fs.Lookup("server") != nil {
				mixed := false
				fs.Visit(func(f *flag.Flag) {
					switch f.Name {
					case "server", "scope", "rules", "write":
						mixed = true
					}
				})
				if mixed {
					return errors.New("--grants 与单独的授权参数不能混用")
				}
			}
			file, err := os.Open(grants)
			if err != nil {
				return err
			}
			defer file.Close()
			raw, err := io.ReadAll(io.LimitReader(file, (256<<10)+1))
			if err != nil || len(raw) > 256<<10 || !json.Valid(raw) {
				return errors.New("授权文件格式无效或过大")
			}
			// Keep user-supplied keys intact for strict decoding at the daemon.
			input = struct {
				integration.Registration
				Grants json.RawMessage `json:"grants"`
			}{reg, raw}
		} else {
			if verb == "grant" {
				for _, id := range splitValues(servers) {
					reg.Grants = append(reg.Grants, integration.Grant{Server: id, Scopes: splitValues(scope), Rules: splitValues(rules), Write: splitValues(write)})
				}
			}
			input = reg
		}
	case "webhook":
		path += "/webhook"
		method = "PUT"
		input = map[string]any{"url": hook, "events": splitValues(events)}
	case "unhook":
		path += "/webhook"
		method = "DELETE"
	case "revoke":
		method = "DELETE"
	default:
		path += "/" + verb
	}
	var file *os.File
	if out != "" {
		f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		file = f
		defer file.Close()
	}
	var result map[string]any
	if err := a.call(method, path, input, &result); err != nil {
		if file != nil {
			info, e := file.Stat()
			curr, other := os.Lstat(out)
			if e == nil && other == nil && os.SameFile(info, curr) {
				_ = os.Remove(out)
			}
		}
		return err
	}
	if file != nil {
		for _, name := range []string{"key", "webhook_secret"} {
			if value, ok := result[name].(string); ok {
				if _, err := fmt.Fprintln(file, value); err != nil || file.Sync() != nil {
					return fmt.Errorf("操作已完成但写入密钥失败，请轮换应用 %v 的对应密钥", result["id"])
				}
				delete(result, name)
				result["key_file"] = out
			}
		}
	} else if !a.json && (verb == "grant" || verb == "rotate" || verb == "webhook") {
		fmt.Fprintln(os.Stderr, "下方密钥只显示一次。请妥善保管，不要写入客户端页面或日志。")
	}
	return printJSON(result)
}

// An omitted lifetime on update preserves both forms of the prior grant.
func setAppLifetime(reg *integration.Registration, ttl string, permanent, creating bool, now time.Time) error {
	if permanent && ttl != "" {
		return errors.New("--permanent 与 --ttl 不能同时使用")
	}
	if permanent || ttl == "permanent" {
		reg.Permanent, reg.Expires = true, time.Time{}
		return nil
	}
	if ttl == "" {
		if !creating {
			return nil
		}
		ttl = "720h"
	}
	duration, err := time.ParseDuration(ttl)
	if err != nil || duration <= 0 || duration > 366*24*time.Hour {
		return errors.New("--ttl 需要指定大于零且不超过 366 天的时长，或 permanent")
	}
	reg.Permanent, reg.Expires = false, now.Add(duration)
	return nil
}
