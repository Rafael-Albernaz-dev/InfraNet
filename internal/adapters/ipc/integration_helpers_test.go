package ipc

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"infradesktop/internal/adapters/synthetic"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/testwait"
)

func assertRoundtripAuthCases(t *testing.T, r *running, q Request, cap string) {
	t.Helper()
	for _, tc := range []struct {
		name   string
		change func(*Request)
		want   foundation.Code
	}{
		{"missing", func(q *Request) { q.Session = "" }, foundation.Unauthenticated},
		{"wrong", func(q *Request) { q.Session = strings.Repeat("0", 64) }, foundation.Unauthenticated},
		{"profile", func(q *Request) { q.Profile = "other" }, foundation.ProfileChanged},
		{"activation", func(q *Request) { q.Activation = "old" }, foundation.ProfileChanged},
		{"version", func(q *Request) { q.Version = 2 }, foundation.Version},
		{"operation", func(q *Request) { q.Op = "exec" }, foundation.Invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := q
			tc.change(&x)
			if v := req(t, r, x); v.Code != tc.want || v.Data != nil {
				t.Fatal(v)
			}
		})
	}
	badCap := Request{
		Version: 1, RequestID: "wrongcap", Op: "handshake",
		Profile: foundation.Profile, Capability: strings.Repeat("0", 64),
	}
	if v := req(t, r, badCap); v.Code != foundation.Unauthenticated {
		t.Fatal(v)
	}
	badProf := Request{Version: 1, RequestID: "wrongprofile", Op: "handshake", Profile: "other", Capability: cap}
	if v := req(t, r, badProf); v.Code != foundation.ProfileChanged {
		t.Fatal(v)
	}
}

func assertRoundtripObserveAndTTL(t *testing.T, r *running, clock *atomic.Int64, q Request) {
	t.Helper()
	q.Op, q.Label = "foundation.observe", "L01"
	v := req(t, r, q)
	if v.Code != foundation.OK || v.Data == nil || v.Data.Value == nil || *v.Data.Value != 173 ||
		v.Data.Source != "synthetic" || v.Data.Quality != "synthetic" ||
		v.Data.At != "2026-10-22T16:00:00Z" || v.RequestID != "test" {
		t.Fatal(v)
	}
	q.Label = "/bin/sh"
	if v = req(t, r, q); v.Code != foundation.Invalid {
		t.Fatal(v)
	}
	q.Label, q.Op = "", "foundation.status"
	if v = req(t, r, q); v.Code != foundation.OK || v.Data.Observations != 1 {
		t.Fatal(v)
	}
	clock.Add(int64(foundation.TTL))
	if v = req(t, r, q); v.Code != foundation.Unauthenticated {
		t.Fatal(v)
	}
}

func assertRoundtripRestart(t *testing.T, r *running, q Request) {
	t.Helper()
	client := NewClient(r.dir, uint32(os.Getuid()))
	if v := client.Call(context.Background(), "foundation.status", ""); v.Code != foundation.OK {
		t.Fatal(v)
	}
	r.stop(t)
	for _, name := range []string{"capability", "service.sock"} {
		if _, e := os.Lstat(filepath.Join(r.dir, name)); !os.IsNotExist(e) {
			t.Fatal(name, e)
		}
	}
	if v := client.Call(context.Background(), "foundation.status", ""); v.Code != foundation.Unavailable {
		t.Fatal(v)
	}
	r2 := start(t, synthetic.Source{}, time.Now, r.dir, "second")
	if v := req(t, r2, q); v.Code != foundation.Unauthenticated {
		t.Fatal(v)
	}
	if v := client.Call(context.Background(), "foundation.status", ""); v.Code != foundation.OK || v.Data.Instance != "second" {
		t.Fatal(v)
	}
}

func dialObserveFrame(sock string, q Request, results chan<- Response, errs chan<- error) {
	c, e := net.Dial("unix", sock)
	if e != nil {
		errs <- e
		return
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(Budget + 2*time.Second))
	if e = writeFrame(c, q); e != nil {
		errs <- e
		return
	}
	b, e := readFrame(c)
	if e != nil {
		errs <- e
		return
	}
	var v Response
	if e = json.Unmarshal(b, &v); e != nil {
		errs <- e
		return
	}
	results <- v
}

func awaitConcurrentObserveAndRelease(
	t *testing.T, source blockingSource, r *running, q Request, results chan Response, errors chan error,
) {
	t.Helper()
	for range 2 {
		select {
		case <-source.entered:
		case e := <-errors:
			t.Fatal(e)
		case <-time.After(time.Until(testwait.Limit(t))):
			t.Fatal("work did not start")
		}
	}
	if v := req(t, r, q); v.Code != foundation.Busy {
		t.Fatal(v)
	}
	status := q
	status.Op, status.Label = "foundation.status", ""
	before := time.Now()
	if v := req(t, r, status); v.Code != foundation.OK || v.Data.Observations != 0 {
		t.Fatal(v)
	}
	if time.Since(before) > time.Second*foundation.RaceScale {
		t.Fatal("status serialized behind observation")
	}
	close(source.release)
	for range 2 {
		select {
		case v := <-results:
			if v.Code != foundation.OK {
				t.Fatal(v)
			}
		case e := <-errors:
			t.Fatal(e)
		}
	}
}

func setupUnsafePathCase(t *testing.T, kind, dir, sentinel string) string {
	t.Helper()
	switch kind {
	case "mode":
		os.Chmod(dir, 0755)
	case "file":
		os.WriteFile(filepath.Join(dir, "service.sock"), []byte("preserve"), 0600)
	case "symlink":
		os.Symlink(sentinel, filepath.Join(dir, "service.sock"))
	case "token":
		os.WriteFile(filepath.Join(dir, "capability"), []byte("preserve"), 0600)
	case "locklink":
		os.Symlink(sentinel, filepath.Join(dir, "service.lock"))
	case "socket":
		l, e := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "service.sock"), Net: "unix"})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { l.Close() })
	case "parentlink":
		link := filepath.Join(t.TempDir(), "linked")
		os.Symlink(dir, link)
		return link
	}
	return dir
}
