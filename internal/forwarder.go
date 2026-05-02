package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

// ForwardPayload is the JSON structure sent to target devices.
type ForwardPayload struct {
	Data   string `json:"data"`
	From   string `json:"from"`
	Target string `json:"target"`
}

// Forwarder manages TCP connection pooling and sending.
type Forwarder struct {
	pool  sync.Map // "ip:port" → *net.TCPConn
	wg    sync.WaitGroup
}

func NewForwarder() *Forwarder {
	return &Forwarder{}
}

// Forward sends a rule's data to its target.
// It wraps the data as JSON and sends via TCP or UDP.
func (f *Forwarder) Forward(rule Rule, srcAddr string) error {
	dataBytes, err := DecodeString(rule.Data)
	if err != nil {
		return fmt.Errorf("decode data: %w", err)
	}

	// Hex data: send raw bytes (projectors, serial devices, etc.)
	if strings.HasPrefix(rule.Data, "hex:") {
		switch rule.Type {
		case "tcp":
			return f.SendTCP(rule.IP, rule.Port, dataBytes)
		case "udp":
			return f.SendUDP(rule.IP, rule.Port, dataBytes)
		default:
			return fmt.Errorf("unknown protocol: %s", rule.Type)
		}
	}

	// Plain text: wrap in JSON
	payload := ForwardPayload{
		Data:   string(dataBytes),
		From:   srcAddr,
		Target: fmt.Sprintf("%s:%d", rule.IP, rule.Port),
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}

	switch rule.Type {
	case "tcp":
		return f.tcpSend(rule.IP, rule.Port, jsonBytes)
	case "udp":
		return f.udpSend(rule.IP, rule.Port, jsonBytes)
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
		f.pool.Delete(addr)
		conn, err = f.getOrDial(addr)
		if err != nil {
			return fmt.Errorf("reconnect failed: %w", err)
		}
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write(data); err != nil {
			f.pool.Delete(addr)
			return fmt.Errorf("write failed after reconnect: %w", err)
		}
	}
	return nil
}

// SendUDP sends raw bytes via UDP (no JSON wrap, for scene steps).
func (f *Forwarder) SendUDP(ip string, port int, data []byte) error {
	addr := fmt.Sprintf("%s:%d", ip, port)
	conn, err := net.DialTimeout("udp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("dial udp: %w", err)
	}
	defer conn.Close()

	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write(data); err != nil {
		return fmt.Errorf("udp write: %w", err)
	}
	return nil
}

func (f *Forwarder) tcpSend(ip string, port int, data []byte) error {
	return f.SendTCP(ip, port, data)
}

func (f *Forwarder) udpSend(ip string, port int, data []byte) error {
	return f.SendUDP(ip, port, data)
}

func (f *Forwarder) getOrDial(addr string) (*net.TCPConn, error) {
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
	f.pool.Store(addr, conn)
	return conn, nil
}

// connHealthy checks if a TCP connection is alive via zero-byte write.
func connHealthy(conn *net.TCPConn) bool {
	conn.SetWriteDeadline(time.Now().Add(1 * time.Second))
	_, err := conn.Write([]byte{})
	return err == nil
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
func RunScene(ctx context.Context, fwd *Forwarder, scene Scene, srcAddr string, logger *log.Logger) {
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
