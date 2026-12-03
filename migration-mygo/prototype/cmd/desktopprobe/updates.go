package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"
)

// An in-memory source: only synthetic failing bytes, no archive or network fallback.
type probeUpdateSource struct {
	mode   atomic.Int32
	checks atomic.Int32
}

func (s *probeUpdateSource) Manifest(ctx context.Context, pre bool) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.checks.Add(1)
	switch s.mode.Load() {
	case 1:
		return io.NopCloser(strings.NewReader(`{"version":"0.0.1","url":"probe:unavailable","signature":"probe-only","size":1}`)), nil
	case 2:
		return io.NopCloser(strings.NewReader(`{"version":"99.0.0","url":"probe:unavailable","signature":"probe-only","size":1,"notes":"## 隔离测试版本\n\n此清单仅验证原生更新窗口；没有可下载资源，不会安装。"}`)), nil
	case 3:
		return io.NopCloser(strings.NewReader(`{"version":"99.0.0","url":"probe:progress-failure","signature":"invalid-probe-signature","size":1048576,"notes":"## 下载失败演练\n\n仅生成内存测试字节，约两秒后模拟连接中断；可重试或取消，不提供安装包。"}`)), nil
	default:
		return nil, fmt.Errorf("隔离探针：模拟更新源不可用，可切换场景后重试")
	}
}

func (*probeUpdateSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	if url == "probe:progress-failure" {
		return &probeProgressReader{ctx: ctx, closed: make(chan struct{})}, nil
	}
	return nil, fmt.Errorf("隔离探针禁止下载和安装：没有更新包")
}

// Always fails before EOF, so the updater can never reach archive installation.
type probeProgressReader struct {
	ctx    context.Context
	closed chan struct{}
	once   atomic.Bool
	read   int
}

func (r *probeProgressReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	timer := time.NewTimer(80 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	case <-r.closed:
		return 0, io.ErrClosedPipe
	case <-timer.C:
	}
	if r.read >= 512*1024 {
		return 0, fmt.Errorf("隔离探针：模拟下载中断，可重试")
	}
	n := min(len(p), 16*1024, 512*1024-r.read)
	clear(p[:n])
	r.read += n
	return n, nil
}

func (r *probeProgressReader) Close() error {
	if r.once.CompareAndSwap(false, true) {
		close(r.closed)
	}
	return nil
}
