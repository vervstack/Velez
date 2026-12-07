package cronjobs

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestScheduleNext(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		expression string
		after      string
		want       string
	}{
		{name: "minute", expression: everyMinuteSchedule, after: "2026-12-07T03:00:10Z", want: "2026-12-07T03:01:00Z"},
		{name: "daily", expression: "0 3 * * *", after: "2026-12-07T04:00:00Z", want: "2026-12-08T03:00:00Z"},
		{name: "leap day", expression: "0 0 29 2 *", after: "2027-01-01T00:00:00Z", want: "2028-02-29T00:00:00Z"},
		{name: "utc", expression: "0 3 * * *", after: "2026-12-07T05:30:00+03:00", want: "2026-12-07T03:00:00Z"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			schedule, err := ParseSchedule(tc.expression)
			require.NoError(t, err)

			after, err := time.Parse(time.RFC3339, tc.after)
			require.NoError(t, err)

			want, err := time.Parse(time.RFC3339, tc.want)
			require.NoError(t, err)
			require.Equal(t, want, schedule.Next(after))
		})
	}
}

func TestScheduleRejectsInvalidExpressions(t *testing.T) {
	t.Parallel()

	expressions := []string{"", "@daily", "TZ=Europe/Moscow 0 0 * * *", "0 0 * *", "60 * * * *", "* * * * * *"}
	for _, expression := range expressions {
		_, err := ParseSchedule(expression)
		require.Error(t, err)
	}
}
