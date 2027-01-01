package domain

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	redisMasterOutputLines = 2
	redisBaseCmdTokens     = 8
	redisReplicaCmdCap     = 8
)

type RedisSentinelConfig struct {
	MasterHost   string
	MasterPort   uint32
	Password     string
	Quorum       int
	AnnounceIP   string
	AnnouncePort uint32
	Port         uint32
}

func RenderRedisSentinelConfig(cfg RedisSentinelConfig) string {
	port := cfg.Port
	if port == 0 {
		port = RedisSentinelPort
	}

	masterPort := cfg.MasterPort
	if masterPort == 0 {
		masterPort = RedisDefaultPort
	}

	password := quoteRedisConfigValue(cfg.Password)

	var b strings.Builder

	fmt.Fprintf(&b, "bind 0.0.0.0\nprotected-mode no\nport %d\ndir /tmp\nrequirepass %s\n", port, password)
	fmt.Fprintf(
		&b,
		"sentinel monitor %s %s %d %d\n",
		RedisSentinelMasterName, cfg.MasterHost, masterPort, cfg.Quorum,
	)
	fmt.Fprintf(&b, "sentinel auth-pass %s %s\n", RedisSentinelMasterName, password)
	fmt.Fprintf(
		&b,
		"sentinel down-after-milliseconds %s %d\n", RedisSentinelMasterName, redisDownAfterMilliseconds,
	)
	fmt.Fprintf(
		&b,
		"sentinel failover-timeout %s %d\n", RedisSentinelMasterName, redisFailoverTimeout,
	)
	fmt.Fprintf(
		&b,
		"sentinel parallel-syncs %s %d\n", RedisSentinelMasterName, redisParallelSyncs,
	)
	fmt.Fprintf(&b, "sentinel resolve-hostnames yes\n")

	if cfg.AnnounceIP != "" {
		fmt.Fprintf(&b, "sentinel announce-ip %s\n", quoteRedisConfigValue(cfg.AnnounceIP))
	}

	if cfg.AnnouncePort != 0 {
		fmt.Fprintf(&b, "sentinel announce-port %d\n", cfg.AnnouncePort)
	}

	return b.String()
}

func quoteRedisConfigValue(value string) string {
	if value != "" && strings.ContainsAny(value, " \t"+redisConfigQuoteSpecialChars) {
		escaped := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(value)

		return "\"" + escaped + "\""
	}

	return value
}

// RedisServerShellCommand encodes a redis-server command for parser.FromCommand
// (which splits Command on plain spaces) using ${IFS} word separators.
func RedisServerShellCommand(extraArgs ...string) string {
	tokens := make([]string, 0, redisBaseCmdTokens+len(extraArgs))

	tokens = append(tokens,
		"exec",
		"redis-server",
		"--appendonly",
		"yes",
		"--requirepass",
		`"$REDIS_PASSWORD"`,
		"--masterauth",
		`"$REDIS_PASSWORD"`,
	)
	tokens = append(tokens, extraArgs...)

	return "sh -c " + strings.Join(tokens, "${IFS}")
}

func RedisStandaloneShellCommand() string {
	return RedisServerShellCommand()
}

func RedisReplicaShellCommand(masterHost string, masterPort uint32, announceHost string, announcePort uint32) string {
	extra := make([]string, 0, redisReplicaCmdCap)

	extra = append(extra, "--replicaof", masterHost, strconv.Itoa(int(masterPort)))

	if announceHost != "" {
		port := announcePort
		if port == 0 {
			port = RedisDefaultPort
		}

		extra = append(extra, "--replica-announce-ip", announceHost, "--replica-announce-port", strconv.Itoa(int(port)))
	}

	return RedisServerShellCommand(extra...)
}

func ParseRedisHostPort(endpoint string) (string, uint32, error) {
	host, portText, err := net.SplitHostPort(strings.TrimSpace(endpoint))
	if err != nil || host == "" {
		return "", 0, rerrors.Wrap(user_errors.ErrRedisEndpointInvalid)
	}

	port64, err := strconv.ParseUint(portText, 10, 32)
	if err != nil || port64 == 0 || port64 > 65535 {
		return "", 0, rerrors.Wrap(user_errors.ErrRedisEndpointInvalid)
	}

	return host, uint32(port64), nil
}

// ParseRedisSentinelMaster parses `SENTINEL get-master-addr-by-name` two-line output.
func ParseRedisSentinelMaster(output string) (string, uint32, error) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != redisMasterOutputLines {
		return "", 0, rerrors.Wrap(user_errors.ErrRedisMasterOutputInvalid)
	}

	host := strings.Trim(strings.TrimSpace(lines[0]), `"`)
	port64, err := strconv.ParseUint(strings.Trim(strings.TrimSpace(lines[1]), `"`), 10, 32)

	if host == "" || err != nil || port64 == 0 || port64 > 65535 {
		return "", 0, rerrors.Wrap(user_errors.ErrRedisMasterOutputInvalid)
	}

	return host, uint32(port64), nil
}
