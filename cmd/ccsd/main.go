package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"go-ccs-sys/internal"
)

var (
	infoLog  *log.Logger
	debugLog *log.Logger

	configFilePath string
)

func main() {
	// Fatal errors: pause so user can read when double-clicked
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "\nFATAL: %v\n", r)
			pauseBeforeExit()
		}
	}()

	configPath := flag.String("c", "", "path to config file")
	pidFile := flag.String("p", "", "path to PID file")
	logDir := flag.String("l", "", "path to log directory")
	flag.Parse()

	exeDir := exeDir()
	if *configPath == "" {
		*configPath = filepath.Join(exeDir, "config.json")
	}
	if *pidFile == "" {
		*pidFile = filepath.Join(exeDir, "ccsd.pid")
	}
	if *logDir == "" {
		*logDir = filepath.Join(exeDir, "log")
	}

	configFilePath = *configPath

	dw, err := newDailyWriter(*logDir)
	if err != nil {
		fatalf("open log dir %s: %v", *logDir, err)
	}
	defer dw.Close()

	infoLog = log.New(io.MultiWriter(os.Stdout, dw), "", log.LstdFlags)
	debugLog = log.New(dw, "", log.LstdFlags)

	// Load or create config
	cfg, err := internal.LoadConfig(*configPath)
	if err != nil {
		if errors.Is(err, internal.ErrConfigNotFound) {
			cfg = internal.DefaultConfig()
			internal.SetConfig(cfg)
			if err := internal.SaveConfig(*configPath, cfg); err != nil {
				infoLog.Printf("[WARN] could not save default config: %v", err)
			} else {
				infoLog.Printf("[INFO] created default config: %s", *configPath)
			}
		} else {
			fatalf("load config: %v", err)
		}
	}
	internal.SetConfig(cfg)
	debugLog.Printf("config: %d rules, %d scenes", len(cfg.Rules), len(cfg.Scenes))

	localIP, err := detectLocalIP()
	if err != nil {
		fatalf("[FATAL] detect local ip: %v", err)
	}
	debugLog.Printf("local IP: %s", localIP)

	if err := os.WriteFile(*pidFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0644); err != nil {
		fatalf("[FATAL] write pid file: %v", err)
	}
	defer os.Remove(*pidFile)

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	fwd := internal.NewForwarder()
	recvCh := make(chan internal.RawMessage, 256)

	tcpAddr := fmt.Sprintf(":%d", cfg.Listen.TCPPort)
	tcpLn, err := net.Listen("tcp", tcpAddr)
	if err != nil {
		fatalf("[FATAL] tcp listen %s: %v", tcpAddr, err)
	}
	debugLog.Printf("TCP :%d", cfg.Listen.TCPPort)
	wg.Add(1)
	go tcpAcceptLoop(ctx, &wg, tcpLn, recvCh)

	udpAddr := fmt.Sprintf(":%d", cfg.Listen.UDPPort)
	udpConn, err := net.ListenPacket("udp", udpAddr)
	if err != nil {
		fatalf("[FATAL] udp listen %s: %v", udpAddr, err)
	}
	debugLog.Printf("UDP :%d", cfg.Listen.UDPPort)
	wg.Add(1)
	go udpReadLoop(ctx, &wg, udpConn, recvCh)

	wg.Add(1)
	go func() {
		defer wg.Done()
		dispatchLoop(ctx, fwd, recvCh)
	}()

	infoLog.Printf("[STARTED] pid:%d  TCP:%d  UDP:%d  config:%s",
		os.Getpid(), cfg.Listen.TCPPort, cfg.Listen.UDPPort, *configPath)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	if runtime.GOOS != "windows" {
		signal.Notify(sigCh, syscall.SIGHUP)
	}

		// Interactive console — only if running in a real terminal
	if isTerminal() {
		go interactiveConsole(ctx, cancel)
	}

	// Wait loop
	for {
		select {
		case sig := <-sigCh:
			switch sig {
			case syscall.SIGHUP:
				infoLog.Printf("[RELOAD] reloading config...")
				newCfg, err := internal.LoadConfig(configFilePath)
				if err != nil {
					infoLog.Printf("[RELOAD] failed: %v", err)
				} else {
					internal.SetConfig(newCfg)
					infoLog.Printf("[RELOAD] ok: %d rules, %d scenes", len(newCfg.Rules), len(newCfg.Scenes))
				}
				continue
			default:
				infoLog.Printf("[STOP] signal %s, shutting down...", sig)
			}
		case <-ctx.Done():
		}
		break
	}

	cancel()
	tcpLn.Close()
	udpConn.Close()
	close(recvCh)
	wg.Wait()
	fwd.Drain()
	infoLog.Printf("[STOPPED] ccsd exited")
}

// --- Interactive Console ---

func interactiveConsole(ctx context.Context, cancel context.CancelFunc) {
	scanner := bufio.NewScanner(os.Stdin)
	printBanner()

	for {
		fmt.Print("ccs> ")
		if !scanner.Scan() {
			cancel()
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		switch strings.ToLower(line) {
		case "status", "s":
			cfg := internal.GetConfig()
			fmt.Printf("  Rules:   %d\n", len(cfg.Rules))
			fmt.Printf("  Scenes:  %d\n", len(cfg.Scenes))
			fmt.Printf("  TCP:     :%d\n", cfg.Listen.TCPPort)
			fmt.Printf("  UDP:     :%d\n", cfg.Listen.UDPPort)
			fmt.Printf("  PID:     %d\n\n", os.Getpid())

		case "reload", "r":
			newCfg, err := internal.LoadConfig(configFilePath)
			if err != nil {
				fmt.Printf("  FAILED: %v\n\n", err)
			} else {
				internal.SetConfig(newCfg)
				fmt.Printf("  OK: %d rules, %d scenes\n\n", len(newCfg.Rules), len(newCfg.Scenes))
			}

		case "stop", "quit", "exit", "q":
			fmt.Println("  shutting down...")
			go cancel()
			return

		case "help", "h", "?":
			printHelp()

		case "clear", "cls":
			fmt.Print("\033[2J\033[H")

		default:
			fmt.Printf("  unknown: %s (type help)\n\n", line)
		}

		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}

func printBanner() {
	cfg := internal.GetConfig()
	fmt.Println()
	fmt.Println("  +------------------------------------+")
	fmt.Println("  |      CCS  Central Control          |")
	fmt.Println("  +------------------------------------+")
	fmt.Printf("  |  TCP:%-4d   UDP:%-4d              |\n", cfg.Listen.TCPPort, cfg.Listen.UDPPort)
	fmt.Printf("  |  Rules:%-4d  Scenes:%-4d           |\n", len(cfg.Rules), len(cfg.Scenes))
	fmt.Printf("  |  PID: %-5d                        |\n", os.Getpid())
	fmt.Println("  +------------------------------------+")
	printHelp()
}

func printHelp() {
	fmt.Println()
	fmt.Println("  Commands:")
	fmt.Println("    status, s     Show status")
	fmt.Println("    reload, r     Reload config")
	fmt.Println("    stop, q       Stop daemon")
	fmt.Println("    clear         Clear screen")
	fmt.Println("    help, ?       Show this help")
	fmt.Println()
}

// --- TCP / UDP / Dispatch ---

func dispatchLoop(ctx context.Context, fwd *internal.Forwarder, recvCh <-chan internal.RawMessage) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-recvCh:
			if !ok {
				return
			}
			handleMessage(ctx, fwd, msg)
		}
	}
}

func tcpAcceptLoop(ctx context.Context, wg *sync.WaitGroup, ln net.Listener, recvCh chan<- internal.RawMessage) {
	defer wg.Done()
	defer ln.Close()
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					continue
				}
				debugLog.Printf("tcp accept: %v", err)
				continue
			}
		}
		wg.Add(1)
		go tcpReadLoop(ctx, wg, conn, recvCh)
	}
}

func tcpReadLoop(ctx context.Context, wg *sync.WaitGroup, conn net.Conn, recvCh chan<- internal.RawMessage) {
	defer wg.Done()
	defer conn.Close()
	srcAddr := conn.RemoteAddr().String()
	buf := make([]byte, 4096)
	for {
		conn.SetReadDeadline(deadline(ctx))
		n, err := conn.Read(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			debugLog.Printf("tcp read %s: %v", srcAddr, err)
			return
		}
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			select {
			case recvCh <- internal.RawMessage{Data: data, SrcAddr: srcAddr}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func udpReadLoop(ctx context.Context, wg *sync.WaitGroup, conn net.PacketConn, recvCh chan<- internal.RawMessage) {
	defer wg.Done()
	defer conn.Close()
	buf := make([]byte, 4096)
	for {
		conn.SetReadDeadline(deadline(ctx))
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			debugLog.Printf("udp read: %v", err)
			continue
		}
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			select {
			case recvCh <- internal.RawMessage{Data: data, SrcAddr: addr.String()}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func handleMessage(ctx context.Context, fwd *internal.Forwarder, msg internal.RawMessage) {
	cfg := internal.GetConfig()
	if cfg == nil {
		return
	}
	hexStr := internal.BytesToHex(msg.Data)

	for _, rule := range cfg.Rules {
		if internal.Match(msg.Data, rule.Match) {
			infoLog.Printf("[MATCH] rule %q from %s -> %s:%d [%s]", rule.Match, msg.SrcAddr, rule.IP, rule.Port, hexStr)
			go func(r internal.Rule) {
				if err := fwd.Forward(r, msg.SrcAddr); err != nil {
					infoLog.Printf("[ERROR] forward %s:%d: %v", r.IP, r.Port, err)
				}
			}(rule)
		}
	}

	for _, scene := range cfg.Scenes {
		if internal.Match(msg.Data, scene.Match) {
			infoLog.Printf("[SCENE] %q from %s [%s]", scene.Match, msg.SrcAddr, hexStr)
			go internal.RunScene(ctx, fwd, scene, debugLog)
		}
	}
}

// --- Helpers ---

func detectLocalIP() (string, error) {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

func deadline(ctx context.Context) time.Time {
	select {
	case <-ctx.Done():
		return time.Now()
	default:
		return time.Now().Add(500 * time.Millisecond)
	}
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func fatalf(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	if infoLog != nil {
		infoLog.Printf("[FATAL] %s", msg)
	} else {
		fmt.Fprintf(os.Stderr, "[FATAL] %s\n", msg)
	}
	pauseBeforeExit()
	os.Exit(1)
}

func pauseBeforeExit() {
	if isTerminal() {
		fmt.Print("\nPress Enter to exit...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}

// dailyWriter writes to date-stamped log files, rotating at midnight.
type dailyWriter struct {
	dir  string
	mu   sync.Mutex
	file *os.File
	day  string
}

func newDailyWriter(dir string) (*dailyWriter, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	dw := &dailyWriter{dir: dir}
	if err := dw.rotate(); err != nil {
		return nil, err
	}
	return dw, nil
}

func (dw *dailyWriter) Write(p []byte) (int, error) {
	dw.mu.Lock()
	defer dw.mu.Unlock()

	today := time.Now().Format("2006-01-02")
	if today != dw.day {
		if err := dw.rotate(); err != nil {
			return 0, err
		}
	}
	return dw.file.Write(p)
}

func (dw *dailyWriter) rotate() error {
	if dw.file != nil {
		dw.file.Close()
	}
	dw.day = time.Now().Format("2006-01-02")
	name := fmt.Sprintf("ccsd-%s.log", dw.day)
	f, err := os.OpenFile(filepath.Join(dw.dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	dw.file = f
	go dw.cleanOldLogs()
	return nil
}

func (dw *dailyWriter) cleanOldLogs() {
	cutoff := time.Now().AddDate(0, -1, 0)
	entries, err := os.ReadDir(dw.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if !strings.HasPrefix(e.Name(), "ccsd-") || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		dateStr := strings.TrimPrefix(e.Name(), "ccsd-")
		dateStr = strings.TrimSuffix(dateStr, ".log")
		t, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			continue
		}
		if t.Before(cutoff) {
			os.Remove(filepath.Join(dw.dir, e.Name()))
		}
	}
}

func (dw *dailyWriter) Close() error {
	if dw.file != nil {
		return dw.file.Close()
	}
	return nil
}
