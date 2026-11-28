package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"realmctl/internal/api"
	"realmctl/internal/engine"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/paths"
	"realmctl/internal/resolve"
	"realmctl/internal/store"
	"realmctl/internal/supervise"
)

func Serve(dataDir, listenOverride string) error {
	lock, err := paths.Lock(dataDir)
	if err != nil {
		return err
	}
	defer lock.Close()

	statePath := filepath.Join(dataDir, "state.json")
	_, statErr := os.Stat(statePath)
	fresh := os.IsNotExist(statErr)

	st, err := store.Open(dataDir)
	if err != nil {
		return err
	}
	if listenOverride != "" {
		listen := listenOverride
		if err := st.Update(func(state *model.State) error {
			_, err := ops.UpdateSettings(state, ops.SettingsIn{APIListen: &listen})
			return err
		}); err != nil {
			return err
		}
	}

	exe, err := paths.ExePath()
	if err != nil {
		return err
	}
	eng := engine.New(dataDir, filepath.Dir(exe), st, resolve.Lookup, supervise.New())
	snap := st.Snapshot()
	fmt.Printf("realmctl 正在监听 http://%s\n", snap.Settings.APIListen)
	fmt.Printf("数据目录 %s\n", dataDir)
	if fresh {
		fmt.Printf("新密码已写入 %s\n", st.Path())
	}
	fmt.Println("查看密码：realmctl password")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		eng.Sync(ctx)
		for {
			sec := eng.Store.Snapshot().Settings.DNSIntervalSec
			if sec < 15 {
				sec = 15
			}
			timer := time.NewTimer(time.Duration(sec) * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				eng.Sync(ctx)
			}
		}
	}()

	srv := &http.Server{
		Addr:              snap.Settings.APIListen,
		Handler:           api.New(eng).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ln, err := net.Listen("tcp", snap.Settings.APIListen)
	if err != nil {
		eng.StopRealm()
		return fmt.Errorf("监听 %s：%w", snap.Settings.APIListen, err)
	}
	errCh := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			stop()
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		eng.StopRealm()
		return err
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	eng.StopRealm()
	return nil
}
