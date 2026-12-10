package daemon

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Paths struct {
	Dir   string
	PID   string
	Log   string
	Port  string
	HTTPS string
}

func NewPaths(dataDir string) Paths {
	return Paths{
		Dir:   dataDir,
		PID:   filepath.Join(dataDir, "umean-server.pid"),
		Log:   filepath.Join(dataDir, "umean-server.log"),
		Port:  filepath.Join(dataDir, "umean-server.port"),
		HTTPS: filepath.Join(dataDir, "umean-server.https"),
	}
}

type State struct {
	PID   int
	Port  int
	HTTPS bool
}

func (p Paths) ReadState() (State, error) {
	raw, err := os.ReadFile(p.PID)
	if err != nil {
		return State{}, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return State{}, fmt.Errorf("invalid pid file")
	}
	st := State{PID: pid}
	if b, err := os.ReadFile(p.Port); err == nil {
		st.Port, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	if b, err := os.ReadFile(p.HTTPS); err == nil {
		st.HTTPS = strings.TrimSpace(string(b)) == "1"
	}
	return st, nil
}

func (p Paths) WriteState(pid, port int, https bool) error {
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	httpsVal := "0"
	if https {
		httpsVal = "1"
	}
	if err := os.WriteFile(p.PID, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(p.Port, []byte(strconv.Itoa(port)+"\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(p.HTTPS, []byte(httpsVal+"\n"), 0o644)
}

func (p Paths) ClearState() {
	_ = os.Remove(p.PID)
	_ = os.Remove(p.Port)
	_ = os.Remove(p.HTTPS)
}

func Alive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

func Start(p Paths, port int, https bool, extraArgs []string) error {
	if st, err := p.ReadState(); err == nil && Alive(st.PID) {
		return fmt.Errorf("already running (pid %d)", st.PID)
	} else if err == nil {
		p.ClearState()
	}

	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(p.Log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"run", "--port", strconv.Itoa(port)}
	if https {
		args = append(args, "--https")
	}
	args = append(args, extraArgs...)

	cmd := exec.Command(exe, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	if err := p.WriteState(pid, port, https); err != nil {
		_ = cmd.Process.Kill()
		return err
	}
	// Detach: child continues after parent exits.
	_ = cmd.Process.Release()
	fmt.Printf("started pid=%d port=%d https=%v\nlog=%s\n", pid, port, https, p.Log)
	return nil
}

func Stop(p Paths) error {
	st, err := p.ReadState()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("not running")
		}
		return err
	}
	if !Alive(st.PID) {
		p.ClearState()
		return fmt.Errorf("not running (stale pid %d cleared)", st.PID)
	}
	proc, err := os.FindProcess(st.PID)
	if err != nil {
		return err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !Alive(st.PID) {
			p.ClearState()
			fmt.Printf("stopped pid=%d\n", st.PID)
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = proc.Kill()
	p.ClearState()
	fmt.Printf("killed pid=%d\n", st.PID)
	return nil
}

func Status(p Paths) {
	st, err := p.ReadState()
	if err != nil || !Alive(st.PID) {
		if err == nil {
			p.ClearState()
		}
		fmt.Println("status: stopped")
		return
	}
	proto := "http"
	if st.HTTPS {
		proto = "https"
	}
	fmt.Printf("status: running\npid: %d\nport: %d\nproto: %s\n", st.PID, st.Port, proto)
}

func Restart(p Paths, port int, https bool, portSet, httpsSet bool, extraArgs []string) error {
	prev, err := p.ReadState()
	running := err == nil && Alive(prev.PID)
	if running {
		_ = Stop(p)
	}
	if !portSet && prev.Port > 0 {
		port = prev.Port
	}
	if !httpsSet {
		https = prev.HTTPS
	}
	if port <= 0 {
		if https {
			port = 8443
		} else {
			port = 8080
		}
	}
	return Start(p, port, https, extraArgs)
}
