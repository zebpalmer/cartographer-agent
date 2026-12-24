package internal

import (
	"cartographer-go-agent/collectors"
	"cartographer-go-agent/configuration"
	"testing"
	"time"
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
