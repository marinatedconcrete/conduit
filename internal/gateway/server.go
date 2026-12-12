package gateway

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

type limits struct {
	streams           int
	dial, drain, idle time.Duration
}

var defaults = limits{64, 10 * time.Second, 20 * time.Second, 5 * time.Minute}

// Run serves one destination until the context ends.
func Run(ctx context.Context, args []string) error {
	c, err := parse(args)
	if err != nil {
		return err
	}
	tun, err := openTunnel(c)
	if err != nil {
		return err
	}
	defer tun.close()
	ln, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(c.listen))
	if err != nil {
		return errors.New("listen failed")
	}
	log.Print("listening")
	err = serve(ctx, ln, tun, c, defaults)
	log.Print("stopped")
	return err
}

func serve(ctx context.Context, ln *net.TCPListener, tun *tunnel, c config, l limits) error {
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	active, cancel := context.WithCancel(context.Background())
	defer cancel()
	slots := make(chan struct{}, l.streams)
	var wg sync.WaitGroup
	report := rateLimitedLog()
	var result error
	for {
		client, err := ln.AcceptTCP()
		if err != nil {
			if ctx.Err() == nil {
				result = errors.New("accept failed")
			}
			break
		}
		select {
		case slots <- struct{}{}:
			wg.Go(func() {
				defer func() { <-slots }()
				defer func() { _ = client.Close() }()
				dial, done := context.WithTimeout(ctx, l.dial)
				remote, err := tun.stack.DialContextTCPAddrPort(dial, c.target)
				done()
				if err != nil {
					report("dial failed")
					return
				}
				defer func() { _ = remote.Close() }()
				if !relay(active, client, remote, l.idle) {
					report("transfer interrupted")
				}
			})
		default:
			_ = client.Close()
			report("stream limit reached")
		}
	}
	_ = ln.Close()
	timer := time.AfterFunc(l.drain, cancel)
	defer timer.Stop()
	wg.Wait()
	return result
}

func rateLimitedLog() func(string) {
	var mu sync.Mutex
	var next time.Time
	return func(category string) {
		mu.Lock()
		defer mu.Unlock()
		if time.Now().After(next) {
			log.Print(category)
			next = time.Now().Add(time.Second)
		}
	}
}

type stream interface {
	net.Conn
	CloseWrite() error
}

type writer struct {
	dst   stream
	timer *time.Timer
	idle  time.Duration
}

func (w writer) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	if n > 0 {
		w.timer.Reset(w.idle)
	}
	return n, err
}

func relay(ctx context.Context, a, b stream, idle time.Duration) bool {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(idle, cancel)
	defer timer.Stop()
	stop := context.AfterFunc(ctx, func() { _ = a.Close(); _ = b.Close() })
	defer stop()
	done := make(chan error, 2)
	pump := func(dst, src stream) {
		_, err := io.Copy(writer{dst, timer, idle}, src)
		if err == nil {
			err = dst.CloseWrite()
		}
		done <- err
	}
	go pump(a, b)
	go pump(b, a)
	first := <-done
	if first != nil {
		cancel()
	}
	return <-done == nil && first == nil && ctx.Err() == nil
}
