package download

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestResumeAfterTruncatedResponse(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			w.Header().Set("Content-Length", "6")
			_, _ = w.Write([]byte("abc"))
			return
		}
		if r.Header.Get("Range") != "bytes=3-" {
			t.Errorf("range=%q", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Range", "bytes 3-5/6")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = fmt.Fprint(w, "def")
	}))
	defer srv.Close()
	var dst bytes.Buffer
	err := download(context.Background(), srv.Client(), "", srv.URL, 6, &dst, nil, func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if dst.String() != "abcdef" || requests != 2 {
		t.Fatalf("body=%q requests=%d", dst.String(), requests)
	}
}
