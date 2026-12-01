package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestReloadableHTTPServerSwapsGenerationAndDrainsOldRequest(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	oldStarted := make(chan struct{})
	releaseOld := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseOld) }) }
	oldServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(oldStarted)
		<-releaseOld
		_, _ = io.WriteString(w, "old")
	})}
	serveHTTP := func(server *http.Server, listener net.Listener) error {
		return server.Serve(listener)
	}
	reloadable := startReloadableHTTPServer(listener, oldServer, serveHTTP)
	t.Cleanup(func() {
		release()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = reloadable.Shutdown(ctx)
	})

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	oldResult := make(chan string, 1)
	oldFailure := make(chan error, 1)
	go func() {
		response, requestErr := client.Get("http://" + listener.Addr().String())
		if requestErr != nil {
			oldFailure <- requestErr
			return
		}
		defer response.Body.Close()
		body, readErr := io.ReadAll(response.Body)
		if readErr != nil {
			oldFailure <- readErr
			return
		}
		oldResult <- string(body)
	}()
	select {
	case <-oldStarted:
	case err := <-reloadable.ServeErrors():
		t.Fatalf("old HTTP server failed: %v", err)
	case <-time.After(time.Second):
		t.Fatal("old request did not reach its handler")
	}

	newServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "new")
	})}
	reloadable.Replace(newServer, serveHTTP)
	response, err := client.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatalf("request did not reach replacement server: %v", err)
	}
	newBody, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || string(newBody) != "new" {
		t.Fatalf("replacement response = %q, error = %v", newBody, err)
	}

	release()
	select {
	case err := <-oldFailure:
		t.Fatalf("old in-flight request failed during drain: %v", err)
	case body := <-oldResult:
		if body != "old" {
			t.Fatalf("old in-flight response = %q, want old", body)
		}
	case <-time.After(time.Second):
		t.Fatal("old in-flight request did not finish")
	}
	client.CloseIdleConnections()
}
