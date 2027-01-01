package domain_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
)

const (
	testPwSpecial         = `pa ss$x"word`
	testPwGroup           = "group-pw"
	redisShellTestTimeout = 10 * time.Second
)

func Test_RedisSentinelConfig_HasRequiredDirectivesAndNoMasterauth(t *testing.T) {
	t.Parallel()

	cfg := domain.RedisSentinelConfig{
		MasterHost: "10.10.0.5",
		MasterPort: 6379,
		Password:   "secretpass",
		Quorum:     2,
	}

	rendered := domain.RenderRedisSentinelConfig(cfg)

	require.Contains(t, rendered, "port 26379\n")
	require.Contains(t, rendered, "bind 0.0.0.0\n")
	require.Contains(t, rendered, "protected-mode no\n")
	require.Contains(t, rendered, "requirepass secretpass\n")
	require.Contains(t, rendered, "sentinel monitor velez-master 10.10.0.5 6379 2\n")
	require.Contains(t, rendered, "sentinel auth-pass velez-master secretpass\n")
	require.Contains(t, rendered, "sentinel down-after-milliseconds velez-master 5000\n")
	require.Contains(t, rendered, "sentinel failover-timeout velez-master 20000\n")
	require.Contains(t, rendered, "sentinel parallel-syncs velez-master 1\n")
	require.Contains(t, rendered, "sentinel resolve-hostnames yes\n")
	require.NotContains(t, rendered, "masterauth")
	require.NotContains(t, rendered, "SENTINEL MEET")
}

func Test_RedisSentinelConfig_QuotesPasswordAndAnnounce(t *testing.T) {
	t.Parallel()

	cfg := domain.RedisSentinelConfig{
		MasterHost:   "cache-master",
		Password:     `pa ss"w\ord`,
		Quorum:       1,
		AnnounceIP:   "10.0.0.9",
		AnnouncePort: 26379,
	}

	rendered := domain.RenderRedisSentinelConfig(cfg)

	require.Contains(t, rendered, `requirepass "pa ss\"w\\ord"`)
	require.Contains(t, rendered, `sentinel auth-pass velez-master "pa ss\"w\\ord"`)
	require.Contains(t, rendered, "sentinel announce-ip 10.0.0.9\n")
	require.Contains(t, rendered, "sentinel announce-port 26379\n")
}

func Test_RedisServerShellCommand_SurvivesParserFromCommand(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	stubPath := filepath.Join(dir, "redis-server")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done\n"
	require.NoError(t, os.WriteFile(stubPath, []byte(script), 0o755))

	for _, tc := range []struct {
		name    string
		command string
		pw      string
		want    []string
	}{
		{
			name:    "standalone special password",
			command: domain.RedisStandaloneShellCommand(),
			pw:      testPwSpecial,
			want:    []string{"--appendonly", "yes", "--requirepass", testPwSpecial, "--masterauth", testPwSpecial},
		},
		{
			name:    "replica args and announce",
			command: domain.RedisReplicaShellCommand("10.1.0.2", 6379, "10.1.0.3", 16379),
			pw:      testPwGroup,
			want: []string{
				"--appendonly", "yes", "--requirepass", testPwGroup, "--masterauth", testPwGroup,
				"--replicaof", "10.1.0.2", "6379",
				"--replica-announce-ip", "10.1.0.3", "--replica-announce-port", "16379",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmdTokens := parser.FromCommand(&tc.command)
			require.Len(t, cmdTokens, 3)
			require.Equal(t, "sh", cmdTokens[0])
			require.Equal(t, "-c", cmdTokens[1])

			execCtx, cancel := context.WithTimeout(context.Background(), redisShellTestTimeout)
			defer cancel()

			cmd := exec.CommandContext(execCtx, cmdTokens[0], cmdTokens[1:]...)

			cmd.Env = append(os.Environ(),
				"PATH="+dir+":"+os.Getenv("PATH"),
				domain.RedisAdminPasswordEnv+"="+tc.pw,
			)

			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))

			got := strings.Split(strings.TrimSpace(string(out)), "\n")
			require.Equal(t, tc.want, got)
		})
	}
}

func Test_ParseRedisSentinelMaster(t *testing.T) {
	t.Parallel()

	host, port, err := domain.ParseRedisSentinelMaster("\"10.2.0.4\"\n\"6379\"\n")
	require.NoError(t, err)
	require.Equal(t, "10.2.0.4", host)
	require.Equal(t, uint32(6379), port)

	_, _, err = domain.ParseRedisSentinelMaster("only-one-line")
	require.Error(t, err)

	_, _, err = domain.ParseRedisSentinelMaster("127.0.0.1\n0\n")
	require.Error(t, err)
}

func Test_RedisSentinelQuorumAndEndpoint(t *testing.T) {
	t.Parallel()

	require.Equal(t, 1, domain.RedisSentinelQuorum(1))
	require.Equal(t, 2, domain.RedisSentinelQuorum(2))
	require.Equal(t, 2, domain.RedisSentinelQuorum(3))
	require.Equal(t, 3, domain.RedisSentinelQuorum(4))

	host, port, err := domain.ParseRedisHostPort("myhost:6379")
	require.NoError(t, err)
	require.Equal(t, "myhost", host)
	require.Equal(t, uint32(6379), port)

	_, _, err = domain.ParseRedisHostPort("myhost")
	require.Error(t, err)

	_, _, err = domain.ParseRedisHostPort("myhost:70000")
	require.Error(t, err)
}

func Test_RedisHelpersDoNotMutateStrings(t *testing.T) {
	t.Parallel()

	name := "redis_cache"
	bare, err := domain.RedisBareName(name)
	require.NoError(t, err)
	require.Equal(t, "cache", bare)
	require.Equal(t, "redis_cache", name)

	group := domain.RedisGroupFromLabels(map[string]string{"velez.redis.group": "g1"}, "cache")
	require.Equal(t, "g1", group)
	require.Equal(t, domain.RedisRoleMaster, domain.RedisRoleFromLabels(nil))
	require.Equal(t, domain.RedisRoleReplica, domain.RedisRoleFromLabels(map[string]string{"velez.redis.role": "replica"}))
}
