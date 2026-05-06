package internal

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"sync"
	"time"
)

// Forwarder manages TCP connection pooling and sending.
type Forwarder struct {
	pool sync.Map  // "ip:port" → *net.TCPConn
	mu   sync.Mutex
}

func NewForwarder() *Forwarder {
	return &Forwarder{}
}

// Forward sends a rule's data to its target as raw bytes.
func (f *Forwarder) Forward(rule Rule) error {
	dataBytes, err := DecodeString(rule.Data)
	if err != nil {
		return fmt.Errorf("decode data: %w", err)
	}

	switch rule.Type {
	case "tcp":
		return f.SendTCP(rule.IP, rule.Port, dataBytes)
	case "udp":
		return f.SendUDP(rule.IP, rule.Port, dataBytes)
	default:
		return fmt.Errorf("unknown protocol: %s", rule.Type)
	}
}

// SendTCP sends raw bytes via TCP (no JSON wrap, for scene steps).
func (f *Forwarder) SendTCP(ip string, port int, data []byte) error {
	addr := fmt.Sprintf("%s:%d", ip, port)

	conn, err := f.getOrDial(addr)
	if err != nil {
		return err
	}

	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write(data); err != nil {
		f.removeConn(addr, conn)
		conn, err = f.getOrDial(addr)
		if err != nil {
			return fmt.Errorf("reconnect failed: %w", err)
		}
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write(data); err != nil {
			f.removeConn(addr, conn)
			return fmt.Errorf("write failed after reconnect: %w", err)
		}
	}
	return nil
}

// SendUDP sends raw bytes via UDP (no JSON wrap, for scene steps).
func (f *Forwarder) SendUDP(ip string, port int, data []byte) error {
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(100 * time.Millisecond)
		}
		conn, err := net.DialTimeout("udp", addr, 5*time.Second)
		if err != nil {
			lastErr = fmt.Errorf("dial udp: %w", err)
			continue
		}
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err = conn.Write(data)
		conn.Close()
		if err != nil {
			lastErr = fmt.Errorf("udp write: %w", err)
			continue
		}
		return nil
	}
	return lastErr
}

func (f *Forwarder) getOrDial(addr string) (*net.TCPConn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if conn, ok := f.pool.Load(addr); ok {
		tcpConn := conn.(*net.TCPConn)
		if connHealthy(tcpConn) {
			return tcpConn, nil
		}
		f.pool.Delete(addr)
		tcpConn.Close()
	}

	tcpConn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("dial tcp %s: %w", addr, err)
	}
	conn := tcpConn.(*net.TCPConn)
	conn.SetKeepAlive(true)
	conn.SetKeepAlivePeriod(30 * time.Second)
	f.pool.Store(addr, conn)
	return conn, nil
}

// removeConn closes conn and removes it from the pool only if the pool
// still holds this exact connection (avoiding races with concurrent reconnects).
func (f *Forwarder) removeConn(addr string, conn *net.TCPConn) {
	f.pool.CompareAndDelete(addr, conn)
	conn.Close()
}

// connHealthy checks if a TCP connection is alive via non-blocking read.
func connHealthy(conn *net.TCPConn) bool {
	conn.SetReadDeadline(time.Now())
	var b [1]byte
	_, err := conn.Read(b[:])
	if err == nil {
		return true
	}
	if err == io.EOF {
		return false
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return true
	}
	return false
}

// Drain closes all pooled TCP connections.
func (f *Forwarder) Drain() {
	f.pool.Range(func(key, value interface{}) bool {
		conn := value.(*net.TCPConn)
		conn.Close()
		return true
	})
}

// RunScene executes a scene's steps sequentially.
// Each step that fails is logged, but execution continues.
func RunScene(ctx context.Context, fwd *Forwarder, scene Scene, logger *log.Logger) {
	for i, step := range scene.Steps {
		select {
		case <-ctx.Done():
			logger.Printf("scene %q cancelled at step %d", scene.Match, i)
			return
		default:
		}

		if err := executeStep(fwd, step, logger); err != nil {
			logger.Printf("scene %q step %d (%s) failed: %v", scene.Match, i, step.Type, err)
		}
	}
	logger.Printf("scene %q completed", scene.Match)
}

func executeStep(fwd *Forwarder, step SceneStep, logger *log.Logger) error {
	switch step.Type {
	case "wol":
		logger.Printf("WOL: sending to %s", step.MAC)
		return SendWOL(step.MAC, "")

	case "wait":
		logger.Printf("WAIT: %d ms", step.MS)
		time.Sleep(time.Duration(step.MS) * time.Millisecond)
		return nil

	case "tcp":
		data, err := DecodeString(step.Data)
		if err != nil {
			return fmt.Errorf("decode tcp data: %w", err)
		}
		logger.Printf("TCP: sending %d bytes to %s:%d", len(data), step.IP, step.Port)
		return fwd.SendTCP(step.IP, step.Port, data)

	case "udp":
		data, err := DecodeString(step.Data)
		if err != nil {
			return fmt.Errorf("decode udp data: %w", err)
		}
		logger.Printf("UDP: sending %d bytes to %s:%d", len(data), step.IP, step.Port)
		return fwd.SendUDP(step.IP, step.Port, data)

	default:
		return fmt.Errorf("unknown step type: %s", step.Type)
	}
}
