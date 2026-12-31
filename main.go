// Sentinel's local incident lab only listens on loopback.
package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"
)

type release struct {
	version string
	slots   chan struct{}
	leak    bool
}

func (r release) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("X-Release", r.version)
	select {
	case r.slots <- struct{}{}:
		if !r.leak {
			defer func() { <-r.slots }()
		}
		w.WriteHeader(http.StatusOK)
	default:
		http.Error(w, "worker pool exhausted", http.StatusServiceUnavailable)
	}
}

func probe(out io.Writer, version string, leak bool) (int, error) {
	r := release{version, make(chan struct{}, 4), leak}
	server := httptest.NewServer(r)
	defer server.Close()
	client := server.Client()
	client.Timeout = 2 * time.Second
	failures := 0
	const requests = 10
	for i := 0; i < requests; i++ {
		resp, err := client.Post(server.URL+"/checkout", "application/json", nil)
		if err != nil {
			return 0, err
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK:
		case http.StatusServiceUnavailable:
			failures++
		default:
			return 0, fmt.Errorf("unexpected response %s", resp.Status)
		}
	}
	fmt.Fprintf(out, "checkout %s  |  %d/%d HTTP 503  |  %d/%d worker slots occupied after traffic\n", version, failures, requests, len(r.slots), cap(r.slots))
	return failures, nil
}

func run(in io.Reader, out io.Writer) error {
	baseline, err := probe(out, "v1", false)
	if err != nil {
		return err
	}
	if baseline != 0 {
		return fmt.Errorf("unhealthy baseline")
	}
	failures, err := probe(out, "v2", true)
	if err != nil {
		return err
	}
	if failures == 0 {
		return fmt.Errorf("expected incident did not occur")
	}
	fmt.Fprintln(out, "Errors appeared after v2. Type rollback to rerun v1 and verify recovery.")
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil || strings.TrimSpace(answer) != "rollback" {
		fmt.Fprintln(out, "No approval. Lab ended without rollback.")
		return nil
	}
	failures, err = probe(out, "v1", false)
	if err != nil {
		return err
	}
	if failures != 0 {
		return fmt.Errorf("recovery failed")
	}
	fmt.Fprintln(out, "Recovery verified.")
	return nil
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
