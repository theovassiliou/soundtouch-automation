package influxconnector

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/theovassiliou/soundtouch-golang"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRetryAfterConnectionFailures(t *testing.T) {
	oldClient, oldDB := http.DefaultClient, influxDB
	devices := soundtouch.GetKnownDevices()
	speaker := soundtouch.Speaker{}
	devices["retry-test"] = &speaker
	t.Cleanup(func() {
		http.DefaultClient, influxDB = oldClient, oldDB
		delete(devices, "retry-test")
	})

	d := NewLogger(Config{InfluxURL: "http://influx.test", Database: "test"})
	calls := 0
	offline := true
	http.DefaultClient = &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		if (calls == 2 || calls == 3) && d.IsEnabled() {
			t.Error("another speaker could retry while a retry is in flight")
		}
		if offline {
			return nil, errors.New("offline")
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})}
	send := func() {
		d.Execute(name, soundtouch.Update{DeviceID: "retry-test", Value: soundtouch.Volume{}}, speaker)
	}
	d.noOfFails = maxNoOfFails - 1
	send()
	send()
	if d.IsEnabled() || calls != 1 {
		t.Fatalf("expected pause after %d failures, got %d calls", maxNoOfFails, calls)
	}

	d.retryAt = time.Now().Add(-time.Second)
	if !d.IsEnabled() {
		t.Fatal("dispatcher cannot retry after pause")
	}
	send()
	if d.IsEnabled() || calls != 2 {
		t.Fatal("failed retry should start another pause")
	}

	d.retryAt = time.Now().Add(-time.Second)
	d.LogMessages = []string{"NowPlaying"}
	send()
	if !d.IsEnabled() || calls != 2 {
		t.Fatal("filtered update should not consume the retry")
	}
	d.LogMessages = nil
	offline = false
	send()
	send()
	if !d.IsEnabled() || d.noOfFails != 0 || calls != 4 {
		t.Fatal("successful retry should resume normal writes")
	}

	d.Disable()
	send()
	if d.IsEnabled() || calls != 4 {
		t.Fatal("manual disable must prevent writes")
	}
	d.Enable()
	send()
	if calls != 5 {
		t.Fatal("manual enable should resume writes")
	}
}
