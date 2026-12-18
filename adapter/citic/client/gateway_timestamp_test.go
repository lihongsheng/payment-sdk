package client

import (
	"testing"
	"time"
)

func TestGatewayTimestampMatchesJava(t *testing.T) {
	for _, tc := range []struct {
		nanos int
		want  string
	}{
		{0, "000000"},
		{999999, "000000"},
		{1000000, "000001"},
		{12000000, "000012"},
		{544987654, "000544"},
		{999999999, "000999"},
	} {
		now := time.Date(2026, 12, 14, 16, 5, 18, tc.nanos, time.UTC)
		if got, want := gatewayTimestamp(now), "2026-12-15-00.05.18."+tc.want; got != want {
			t.Errorf("tranTmpt = %q, want %q", got, want)
		}
	}
}
