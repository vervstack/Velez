package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func TestClickhouseHelpers(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"example", "clickhouse_example"} {
		bare, full, err := NormalizeClickhouseName(name)
		require.NoError(t, err)
		require.Equal(t, "example", bare)
		require.Equal(t, "clickhouse_example", full)
	}

	_, _, err := NormalizeClickhouseName("clickhouse_BAD")
	require.Error(t, err)
	require.Equal(t, "clickhouse/example/admin_password", ClickhouseAdminPasswordSecretRef("example").String())
	require.NoError(t, ValidateClickhouseDatabaseName("db_123"))

	for _, name := range []string{"", "db-name", "db`name", "db; DROP DATABASE system"} {
		require.Error(t, ValidateClickhouseDatabaseName(name))
	}

	lbl := map[string]string{labels.VervServiceLabel: "clickhouse_example", labels.ClickhouseInstanceLabel: "example"}
	require.True(t, IsClickhouseContainer(lbl, "clickhouse_example"))
	require.False(t, IsClickhouseContainer(lbl, "clickhouse_exam"))

	lbl[labels.ClickhouseInstanceLabel] = ""
	require.False(t, IsClickhouseContainer(lbl, "clickhouse_example"))
}
