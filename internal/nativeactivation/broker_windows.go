//go:build windows

package nativeactivation

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type Broker struct {
	listener net.Listener
	Clicks   chan int64
	done     chan struct{}
	once     sync.Once
}

// Open obtains the profile's activation endpoint before opening its database.
// A second process delivers the click and exits without acquiring SQLite.
func Open(ctx context.Context, root, rawURL string) (*Broker, bool, error) {
	identity := ForProfile(root)
	var id int64
	if rawURL != "" {
		var err error
		id, err = identity.Parse(rawURL)
		if err != nil {
			return nil, false, err
		}
	}
	pipe := `\\.\pipe\clip-native-` + identity.Key
	deadline, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if conn, err := winio.DialPipeContext(deadline, pipe); err == nil {
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := fmt.Fprintln(conn, id); err != nil {
			return nil, false, err
		}
		ack, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil || ack != "ok\n" {
			return nil, false, fmt.Errorf("notification activation was not acknowledged: %w", err)
		}
		return nil, true, nil
	} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, false, err
	}
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return nil, false, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return nil, false, err
	}
	listener, err := winio.ListenPipe(pipe, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")", InputBufferSize: 256, OutputBufferSize: 256})
	if err != nil {
		return nil, false, err
	}
	b := &Broker{listener: listener, Clicks: make(chan int64, 16), done: make(chan struct{})}
	if id > 0 {
		b.Clicks <- id
	}
	go b.serve(ctx)
	return b, false, nil
}

func (b *Broker) serve(ctx context.Context) {
	defer close(b.done)
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			return
		}
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		line, readErr := bufio.NewReaderSize(conn, 256).ReadString('\n')
		id, parseErr := strconv.ParseInt(strings.TrimSpace(line), 10, 64)
		if readErr == nil && parseErr == nil && id >= 0 && len(line) < 32 {
			select {
			case b.Clicks <- id:
				_, _ = fmt.Fprintln(conn, "ok")
			case <-ctx.Done():
			}
		}
		_ = conn.Close()
	}
}

func (b *Broker) Close() {
	if b == nil {
		return
	}
	b.once.Do(func() { _ = b.listener.Close(); <-b.done })
}
