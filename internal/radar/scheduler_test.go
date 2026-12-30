package radar

import (
	"testing"
	"time"
)

func TestScheduleConfig(t *testing.T) {
	t.Setenv("RAILWAY_SERVICE_ID", "")
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "")
	t.Setenv("RADAR_AUTO_REFRESH", "")
	t.Setenv("RADAR_REFRESH_INTERVAL", "")
	enabled, interval, err := ScheduleConfig()
	if err != nil || enabled || interval != 6*time.Hour {
		t.Fatalf("local defaults: enabled=%v interval=%v err=%v", enabled, interval, err)
	}
	t.Setenv("RAILWAY_SERVICE_ID", "test-service")
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "production")
	enabled, interval, err = ScheduleConfig()
	if err != nil || !enabled || interval != 6*time.Hour {
		t.Fatalf("Railway production defaults: enabled=%v interval=%v err=%v", enabled, interval, err)
	}
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "preview")
	enabled, _, err = ScheduleConfig()
	if err != nil || enabled {
		t.Fatalf("preview must not refresh: enabled=%v err=%v", enabled, err)
	}
	t.Setenv("RADAR_AUTO_REFRESH", "true")
	t.Setenv("RADAR_REFRESH_INTERVAL", "3h")
	enabled, interval, err = ScheduleConfig()
	if err != nil || !enabled || interval != 3*time.Hour {
		t.Fatalf("override: enabled=%v interval=%v err=%v", enabled, interval, err)
	}
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "production")
	t.Setenv("RADAR_AUTO_REFRESH", "false")
	enabled, _, err = ScheduleConfig()
	if err != nil || enabled {
		t.Fatalf("explicit opt-out: enabled=%v err=%v", enabled, err)
	}
	t.Setenv("RADAR_REFRESH_INTERVAL", "10m")
	if _, _, err = ScheduleConfig(); err == nil {
		t.Fatal("expected invalid interval to fail")
	}
}
