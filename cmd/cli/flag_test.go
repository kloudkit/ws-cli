package cli

import (
	"testing"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func TestSettingBecomesTheDefault(t *testing.T) {
	testutil.UseEnvFixture(t)
	t.Setenv("WS_METRICS_COLLECTORS", " workspace  gpu ")
	t.Setenv("WS_METRICS_PORT", "abc")

	assert.DeepEqual(t, Strings("collectors", nil, "").Setting("metrics.collectors").value, []string{"workspace", "gpu"})
	assert.Equal(t, Int("port", 9100, "").Setting("metrics.port").value, 9100)
}
