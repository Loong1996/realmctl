package supervise

import (
	"os"
	"time"

	"realmctl/internal/meter"
)

// Keep the complete realm.toml for inspection. Pass each worker its own
// unlinked file descriptor so transient configs cannot build up on disk,
// even if the controller is killed between spawn and listener readiness.
func configFile(dir, config string) (*os.File, error) {
	f, err := os.CreateTemp(dir, ".listener-*")
	if err != nil {
		return nil, err
	}
	if err = os.Remove(f.Name()); err == nil {
		_, err = f.WriteString(config)
		if err == nil {
			_, err = f.Seek(0, 0)
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// Realm can remain running if one of its protocol tasks failed to bind.
// Check both transports against the new workers' actual socket descriptors.
func waitForPorts(added map[int]*proc, desired map[int]Unit) []int {
	deadline := time.Now().Add(3 * time.Second)
	var failed []int
	for len(added) > 0 {
		var ids []int
		for port, p := range added {
			if !p.alive() {
				failed = append(failed, port)
				delete(added, port)
			} else {
				ids = append(ids, p.cmd.Process.Pid)
			}
		}
		if len(ids) == 0 {
			break
		}
		sockets, ok := meter.ProcessSockets(ids...)
		if ok {
			for port, p := range added {
				v, u := sockets[port], desired[port]
				if p.alive() && (!u.TCP || v.TCP) && (!u.UDP || v.UDP) {
					delete(added, port)
				}
			}
		}
		if time.Now().After(deadline) {
			for port := range added {
				failed = append(failed, port)
			}
			break
		}
		if len(added) > 0 {
			time.Sleep(20 * time.Millisecond)
		}
	}
	return failed
}
