//go:build darwin

package speech

import (
	"os/exec"
	"sync"
	"syscall"
)

// playFile starts macOS's own audio player on a local clip and returns the
// function that stops it. The player runs in its own process group so that
// stopping one clip cannot reach anything else the app started.
func playFile(path string) func() {
	cmd := exec.Command("/usr/bin/afplay", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			select {
			case <-done:
			default:
			}
		})
	}
}
