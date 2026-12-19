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
	"sync"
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
	fmt.Printf("转发服务已启动，数据目录 %s\n", dataDir)
	fmt.Println("面板不会自动打开。要用时执行 realmctl panel，用完按 Ctrl+C 关掉。")
	if fresh {
		fmt.Printf("本机控制接口的令牌已写入 %s\n", st.Path())
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var syncWG sync.WaitGroup
	syncWG.Add(1)
	go func() {
		defer syncWG.Done()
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
	finish := func() {
		stop()
		syncWG.Wait()
		eng.StopRealm()
	}

	service := api.New(eng)
	srv := &http.Server{
		Addr:              ControlListen,
		Handler:           service.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ln, err := net.Listen("tcp", ControlListen)
	if err != nil {
		finish()
		return fmt.Errorf("监听 %s：%w", ControlListen, err)
	}
	if err := service.Peers.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "服务器远程管理未启动：%v\n", err)
	}
	defer service.Peers.Close()
	syncWG.Add(1)
	go func() { defer syncWG.Done(); service.Monitor(ctx) }()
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
		finish()
		return err
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	syncWG.Wait()
	eng.StopRealm()
	return nil
}
