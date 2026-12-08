package prometheus

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	prom "github.com/prometheus/client_golang/prometheus"

	"github.com/stretchr/testify/require"
)

func TestConfigFromInterface(t *testing.T) {
	cfg := map[string]interface{}{
		"port":            9092,
		"process_metrics": true,
		"go_metrics":      true,
	}
	collectorConfig, err := ParseConfig(cfg)
	require.NoError(t, err)
	duration := 3000
	expectedConfig := &CollectorConfig{
		Port:                    9092,
		ProcessMetrics:          true,
		GoMetrics:               true,
		ReadTimeoutInMillis:     &duration,
		WriteTimeoutInMillis:    &duration,
		DisableUnitSuffix:       false,
		OpenCensusBridgeEnabled: false,
	}
	require.Equal(t, expectedConfig, collectorConfig)
	readTimeout := 1000
	writeTimeout := 2000
	cfg = map[string]interface{}{
		"port":                      9091,
		"process_metrics":           true,
		"go_metrics":                true,
		"read_timeout_in_millis":    1000,
		"write_timeout_in_millis":   2000,
		"opencensus_bridge_enabled": true,
		"disable_unit_suffix":       true,
	}
	collectorConfig, err = ParseConfig(cfg)
	require.NoError(t, err)
	expectedConfig = &CollectorConfig{
		Port:                    9091,
		ProcessMetrics:          true,
		GoMetrics:               true,
		ReadTimeoutInMillis:     &readTimeout,
		WriteTimeoutInMillis:    &writeTimeout,
		OpenCensusBridgeEnabled: true,
		DisableUnitSuffix:       true,
	}
	require.Equal(t, expectedConfig, collectorConfig)
}

func TestExporter(t *testing.T) {
	cfg := map[string]interface{}{
		"port":                    9090,
		"process_metrics":         true,
		"go_metrics":              true,
		"read_timeout_in_millis":  1000,
		"write_timeout_in_millis": 2000,
	}
	ctx, cancel := context.WithCancel(context.Background())
	exporterInstance, err := CreateExporter(ctx, cfg)
	require.NoError(t, err)
	_, ok := exporterInstance.(*Collector)
	require.True(t, ok)
	cancel()
	time.Sleep(time.Millisecond * 200)
}

func TestDefaultRegistryPrefixes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	keep := prom.NewCounter(prom.CounterOpts{Name: "authz_test_kept_total", Help: "kept"})
	drop := prom.NewCounter(prom.CounterOpts{Name: "other_test_dropped_total", Help: "dropped"})
	prom.MustRegister(keep, drop)
	defer prom.Unregister(keep)
	defer prom.Unregister(drop)
	keep.Inc()
	drop.Inc()

	_, err := CreateExporter(ctx, map[string]interface{}{
		"port":                      9097,
		"default_registry_prefixes": []interface{}{"authz_"},
	})
	require.NoError(t, err)

	var body string
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://localhost:9097/metrics")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body = string(b)
		return resp.StatusCode == http.StatusOK
	}, 5*time.Second, 50*time.Millisecond)

	require.Contains(t, body, "authz_test_kept_total 1")
	require.NotContains(t, body, "other_test_dropped_total")
	// The default registry's own go/process collectors must not clash with this registry's.
	require.Contains(t, body, "go_goroutines")
}

func TestDefaultRegistryPrefixesOffByDefault(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := prom.NewCounter(prom.CounterOpts{Name: "authz_test_off_total", Help: "off"})
	prom.MustRegister(c)
	defer prom.Unregister(c)
	c.Inc()

	_, err := CreateExporter(ctx, map[string]interface{}{"port": 9098})
	require.NoError(t, err)

	var body string
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://localhost:9098/metrics")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body = string(b)
		return resp.StatusCode == http.StatusOK
	}, 5*time.Second, 50*time.Millisecond)
	require.NotContains(t, body, "authz_test_off_total")
}
