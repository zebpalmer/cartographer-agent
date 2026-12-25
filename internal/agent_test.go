package internal

import (
	"bufio"
	"cartographer-go-agent/collectors"
	"cartographer-go-agent/configuration"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// A dry run reports once and returns, even when the config file asks for a daemon.
func TestRunAgentDryRunReturnsWhenDaemonized(t *testing.T) {
	config := configuration.Config{DRYRUN: true, Daemonize: true, IntervalMinutes: 10, FQDN: "host.example.com"}

	runs := 0
	collector := collectors.NewCollector("probe", 0, &config, func(*configuration.Config) (interface{}, error) {
		runs++
		return "ok", nil
	})

	done := make(chan struct{})
	go func() {
		RunAgent(config, []*collectors.Collector{collector}, "test", nil)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("dry run did not return")
	}
	if runs != 1 {
		t.Fatalf("collector ran %d times, want 1", runs)
	}
}

// fakeBroker speaks just enough NATS to accept one client. It sends every line it reads to
// lines, and answers pings until mute is closed.
func fakeBroker(t *testing.T, mute <-chan struct{}) (url string, lines <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	out := make(chan string, 100)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = fmt.Fprint(conn, "INFO {\"server_id\":\"test\",\"max_payload\":1048576}\r\n")
		reader := bufio.NewReader(conn)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			out <- line
			if line != "PING" {
				continue
			}
			select {
			case <-mute:
			default:
				_, _ = fmt.Fprint(conn, "PONG\r\n")
			}
		}
	}()
	return "nats://" + listener.Addr().String(), out
}

func TestFlushReportWaitsForTheBroker(t *testing.T) {
	url, lines := fakeBroker(t, make(chan struct{}))
	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	SendReport(configuration.Config{}, map[string]interface{}{"fqdn": "host.example.com"}, nc)
	if err := flushReport(nc, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	// The broker already has the report: nothing here waits for it.
	for {
		select {
		case line := <-lines:
			if strings.Contains(line, "host.example.com") {
				return
			}
		default:
			t.Fatal("flushReport returned before the broker had the report")
		}
	}
}

func TestFlushReportFailsWhenTheBrokerDoesNotAnswer(t *testing.T) {
	mute := make(chan struct{})
	url, _ := fakeBroker(t, mute)
	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	close(mute)
	if err := flushReport(nc, 100*time.Millisecond); err == nil {
		t.Fatal("want an error")
	}
}
