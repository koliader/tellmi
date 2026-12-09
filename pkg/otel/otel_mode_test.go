package otel

import (
	"context"
	"testing"
)

// TestResolve pins the mode table, which is the part of this package that decides
// whether a request can be served at all. Getting it wrong does not produce a
// telemetry warning: it produces a gateway that answers 500 after the export
// timeout, which is how the previous unconditional-exporter behaviour presented.
func TestResolve(t *testing.T) {
	tests := []struct {
		name       string
		cfg        Config
		env        map[string]string
		wantEnable bool
		wantEP     string
	}{
		{
			// The dev default, and the case this whole change exists for: no
			// collector, no endpoint, and the API must still work.
			name:       "dev with nothing set is disabled",
			env:        map[string]string{"ENVIRONMENT": "dev"},
			wantEnable: false,
		},
		{
			// No ENVIRONMENT at all is the same as dev: on a laptop, absent
			// configuration should not mean "try to reach a collector".
			name:       "unset environment is disabled",
			env:        map[string]string{},
			wantEnable: false,
		},
		{
			name:       "docker points at the compose collector",
			env:        map[string]string{"ENVIRONMENT": "docker"},
			wantEnable: true,
			wantEP:     collectorEndpoint,
		},
		{
			name:       "k8s points at the in-cluster collector",
			env:        map[string]string{"ENVIRONMENT": "k8s"},
			wantEnable: true,
			wantEP:     collectorEndpoint,
		},
		{
			// An explicit endpoint is the strongest "there is a collector" signal,
			// so it wins over the environment default.
			name:       "explicit endpoint overrides environment default",
			env:        map[string]string{"ENVIRONMENT": "dev"},
			cfg:        Config{Endpoint: "elsewhere:4317"},
			wantEnable: true,
			wantEP:     "elsewhere:4317",
		},
		{
			name:       "env endpoint used when config is empty",
			env:        map[string]string{"ENVIRONMENT": "dev", envEndpoint: "from-env:4317"},
			wantEnable: true,
			wantEP:     "from-env:4317",
		},
		{
			// Disable must beat an endpoint that is still set, or a deployment
			// could not stop exporting without unsetting the variable too.
			name:       "disabled flag overrides a set endpoint",
			cfg:        Config{Disabled: true, Endpoint: "elsewhere:4317"},
			env:        map[string]string{"ENVIRONMENT": "docker"},
			wantEnable: false,
		},
		{
			name:       "disabled env beats a set endpoint",
			env:        map[string]string{envDisabled: "true", envEndpoint: "elsewhere:4317"},
			wantEnable: false,
		},
		{
			name:       "explicit disabled in config",
			cfg:        Config{Disabled: true},
			env:        map[string]string{"ENVIRONMENT": "k8s"},
			wantEnable: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			// Anything not named by the test must be absent, or the host
			// environment leaks in and decides the result.
			for _, k := range []string{envDisabled, envEndpoint, envEnv} {
				if _, ok := tc.env[k]; !ok {
					t.Setenv(k, "")
				}
			}

			gotEnable, gotEP := resolve(tc.cfg)
			if gotEnable != tc.wantEnable {
				t.Errorf("enabled = %v, want %v (endpoint %q)", gotEnable, tc.wantEnable, gotEP)
			}
			if gotEnable && gotEP != tc.wantEP {
				t.Errorf("endpoint = %q, want %q", gotEP, tc.wantEP)
			}
			// The regression that matters most: a disabled resolve must never
			// hand back an endpoint, or something would try to dial it.
			if !gotEnable && gotEP != "" {
				t.Errorf("disabled but endpoint = %q; must be empty", gotEP)
			}
		})
	}
}

// TestDisabledInitServesMetrics is the reason disabled mode still builds a real
// meter provider: /metrics needs no collector, so it must keep working with no
// observability stack running at all.
func TestDisabledInitServesMetrics(t *testing.T) {
	sdk, err := Init(context.Background(), Config{Disabled: true, ServiceName: "test"})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if sdk.MeterProvider == nil {
		t.Fatal("MeterProvider is nil; /metrics would be empty in dev")
	}
	if sdk.TracerProvider == nil {
		t.Fatal("TracerProvider is nil; instrumentation call sites are not nil-safe")
	}
	// Nil is correct here, and Shutdown must tolerate it.
	if sdk.LoggerProvider != nil {
		t.Error("LoggerProvider should be nil in disabled mode")
	}
	if err := sdk.Shutdown(context.Background()); err != nil {
		t.Errorf("Shutdown on a disabled SDK: %v", err)
	}
}
