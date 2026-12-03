package resource

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseDurationAcceptsZeroToDisableRetention(t *testing.T) {
	t.Parallel()
	d, err := parseDuration("0d")
	require.NoError(t, err)
	require.NotNil(t, d)
	require.Equal(t, time.Duration(0), d.AsDuration())
	require.Equal(t, "0d", formatDuration(d))
}

func TestParseDurationAcceptsWholeDaysUpToThirty(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"1d", "5d", "30d"} {
		d, err := parseDuration(s)
		require.NoError(t, err, s)
		require.Equal(t, s, formatDuration(d))
	}
}

func TestParseDurationRejectsInvalidDays(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"31d", "07d", "-1d", "+3d", "1.5d", "1h", "d", "100d"} {
		_, err := parseDuration(s)
		require.Error(t, err, s)
	}
}
