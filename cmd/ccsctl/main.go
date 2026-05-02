package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func main() {
	configPath := flag.String("c", "", "config file path")
	pidFile := flag.String("p", "", "PID file path")
	flag.Parse()

	exeDir := exeDir()
	if *configPath == "" {
		*configPath = filepath.Join(exeDir, "config.json")
	}
	if *pidFile == "" {
		*pidFile = filepath.Join(exeDir, "ccsd.pid")
	}

	args := flag.Args()
	if len(args) < 1 {
		usage()
		os.Exit(1)
	}

	cmd := args[0]

	switch cmd {
	case "start":
		startCmd(args[1:], *configPath, *pidFile, exeDir)
	case "status":
		pid := readPID(*pidFile)
		alive := processAlive(pid)
		if alive {
			fmt.Printf("ccsd running (pid %d)\n", pid)
		} else {
			fmt.Println("ccsd not running")
			os.Exit(1)
		}
	case "stop":
		if runtime.GOOS == "windows" {
			fmt.Println("Windows: please type 'stop' in the ccsd console window")
			os.Exit(1)
		}
		pid := readPID(*pidFile)
		sendSignal(pid, syscall.SIGTERM, "stop")
	case "reload":
		if runtime.GOOS == "windows" {
			fmt.Println("Windows: please type 'reload' in the ccsd console window")
			os.Exit(1)
		}
		pid := readPID(*pidFile)
		sendSignal(pid, syscall.SIGHUP, "reload")
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage:
  ccsctl start   [-c config.json] [-p ccsd.pid]  Start daemon
  ccsctl status  [-p ccsd.pid]                    Show status
  ccsctl reload  [-p ccsd.pid]                    Reload config
  ccsctl stop    [-p ccsd.pid]                    Stop daemon
`)
}

func startCmd(args []string, configPath, pidFile, exeDir string) {
	fs := flag.NewFlagSet("start", flag.ExitOnError)
	c := fs.String("c", configPath, "config file")
	p := fs.String("p", pidFile, "PID file")
	fs.Parse(args)

	ccsdPath := filepath.Join(exeDir, "ccsd")
	if runtime.GOOS == "windows" {
		ccsdPath += ".exe"
	}
	if _, err := os.Stat(ccsdPath); err != nil {
		if p, err := exec.LookPath("ccsd"); err == nil {
			ccsdPath = p
		} else {
			fmt.Fprintf(os.Stderr, "ccsd not found\n")
			os.Exit(1)
		}
	}

	absConfig, _ := filepath.Abs(*c)
	absPid, _ := filepath.Abs(*p)
	logFile := filepath.Join(filepath.Dir(absPid), "ccsd.log")

	proc := exec.Command(ccsdPath, "-c", absConfig, "-p", absPid, "-l", logFile)
	proc.Stdout = os.Stdout
	proc.Stderr = os.Stderr
	attr := &syscall.SysProcAttr{}
	setDetached(attr)
	proc.SysProcAttr = attr

	if err := proc.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "start ccsd: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("ccsd started (pid %d)\n", proc.Process.Pid)
}

func readPID(pidFile string) int {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read pid file %s: %v\nis ccsd running?\n", pidFile, err)
		os.Exit(1)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		fmt.Fprintf(os.Stderr, "invalid pid in %s: %s\n", pidFile, string(data))
		os.Exit(1)
	}
	return pid
}

func sendSignal(pid int, sig syscall.Signal, name string) {
	proc, err := os.FindProcess(pid)
	if err != nil {
		fmt.Fprintf(os.Stderr, "find process %d: %v\n", pid, err)
		os.Exit(1)
	}
	if err := proc.Signal(sig); err != nil {
		fmt.Fprintf(os.Stderr, "signal %s (pid %d): %v\n", name, pid, err)
		os.Exit(1)
	}
	fmt.Printf("ccsd %s (pid %d)\n", name, pid)
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		// On Windows, FindProcess always succeeds, need actual check
		// For now, assume PID file means running
		return true
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
