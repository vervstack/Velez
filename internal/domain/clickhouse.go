package domain

import (
	"regexp"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	ClickhouseSecretScope                   = "clickhouse"
	ClickhousePendingSecretScope            = "clickhouse-onboarding-pending"
	ClickhouseSourceSecretScope             = "clickhouse-source-pending"
	ClickhouseSecretKeyAdminPassword        = "admin_password"
	ClickhouseAdminUserDefault              = "default"
	ClickhouseDescriptorName                = "clickhouse"
	ClickhouseDataVolumeName                = "clickhouse-data"
	ClickhouseEnvUser                       = "CLICKHOUSE_USER"
	ClickhouseEnvPassword                   = "CLICKHOUSE_PASSWORD"
	ClickhouseEnvAccessManagement           = "CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT"
	ClickhouseConfigPath                    = "/etc/clickhouse-server/config.d/velez.xml"
	ClickhouseConfigDir                     = "/etc/clickhouse-server/config.d"
	ClickhouseDataDir                       = "/var/lib/clickhouse"
	ClickhouseHTTPPort               uint32 = 8123
	ClickhouseNativePort             uint32 = 9000
	ClickhouseInterserverPort        uint32 = 9009
	ClickhouseKeeperClientPort       uint32 = 9181
	ClickhouseRaftPort               uint32 = 9234
	ClickhouseRoleReplica                   = "replica"
	ClickhouseRoleShard                     = "shard"
	ClickhouseDefaultShard           uint32 = 1
	ClickhouseDefaultKeeperId        uint32 = 1
	ClickhouseDataVolumeSuffix              = "-data"
)

var (
	clickhouseIdentifier    = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
	clickhouseAdminUsername = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,63}$`)
)

// NormalizeClickhouseName returns the bare and full service names without mutating caller data.
func NormalizeClickhouseName(name string) (string, string, error) {
	bare := strings.TrimPrefix(strings.TrimSpace(name), labels.ClickhouseNamePrefix)

	err := ValidateInstanceName(bare)
	if err != nil {
		return "", "", rerrors.Wrap(err, "validate clickhouse instance name")
	}

	return bare, labels.ClickhouseNamePrefix + bare, nil
}

func ClickhouseAdminPasswordSecretRef(owner string) SecretRef {
	return SecretRef{Scope: ClickhouseSecretScope, Owner: owner, Key: ClickhouseSecretKeyAdminPassword}
}

func ClickhousePendingPasswordSecretRef(owner string) SecretRef {
	return SecretRef{Scope: ClickhousePendingSecretScope, Owner: owner, Key: ClickhouseSecretKeyAdminPassword}
}

func ClickhouseSourcePasswordSecretRef(owner string) SecretRef {
	return SecretRef{Scope: ClickhouseSourceSecretScope, Owner: owner, Key: ClickhouseSecretKeyAdminPassword}
}

func ValidateClickhouseDatabaseName(name string) error {
	if !clickhouseIdentifier.MatchString(name) {
		return rerrors.Wrap(user_errors.ErrClickhouseDatabaseInvalid)
	}

	return nil
}

// ValidateClickhouseDatabaseManageName additionally refuses system and default databases for create/drop.
func ValidateClickhouseDatabaseManageName(name string) error {
	err := ValidateClickhouseDatabaseName(name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if IsClickhouseSystemDatabase(name) || name == "default" {
		return rerrors.Wrap(user_errors.ErrClickhouseDatabaseSystem)
	}

	return nil
}

func IsClickhouseSystemDatabase(name string) bool {
	switch name {
	case "system", "information_schema", "INFORMATION_SCHEMA":
		return true
	default:
		return false
	}
}

// IsClickhouseListedDatabase filters system databases and an empty default database out of database lists.
func IsClickhouseListedDatabase(name string, tableCount uint64) bool {
	if IsClickhouseSystemDatabase(name) {
		return false
	}

	if name == "default" && tableCount == 0 {
		return false
	}

	return true
}

func QuoteClickhouseIdentifier(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func ClickhouseDataVolumeNameFor(serviceName string) string {
	return serviceName + ClickhouseDataVolumeSuffix
}

// ClickhouseLabels builds the Docker labels stamped on a ClickHouse AAS node.
func ClickhouseLabels(
	serviceName, group string, shard, keeperId uint32, replica, reachableHost string,
) map[string]string {
	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)
	if group == "" {
		group = bare
	}

	if shard == 0 {
		shard = ClickhouseDefaultShard
	}

	if keeperId == 0 {
		keeperId = ClickhouseDefaultKeeperId
	}

	if replica == "" {
		replica = serviceName
	}

	result := map[string]string{
		labels.VervServiceLabel:        serviceName,
		labels.DisplayNameLabel:        bare,
		labels.ClickhouseInstanceLabel: serviceName,
		labels.ClickhouseGroupLabel:    group,
		labels.ClickhouseShardLabel:    strconv.FormatUint(uint64(shard), 10),
		labels.ClickhouseReplicaLabel:  replica,
		labels.ClickhouseKeeperIdLabel: strconv.FormatUint(uint64(keeperId), 10),
	}

	if reachableHost != "" {
		result[labels.ClickhouseReachableHostLabel] = reachableHost
	}

	return result
}

func ClickhouseShardFromLabels(containerLabels map[string]string) uint32 {
	return clickhouseUintLabel(containerLabels, labels.ClickhouseShardLabel, ClickhouseDefaultShard)
}

func ClickhouseKeeperIdFromLabels(containerLabels map[string]string) uint32 {
	return clickhouseUintLabel(containerLabels, labels.ClickhouseKeeperIdLabel, ClickhouseDefaultKeeperId)
}

func ClickhouseGroupFromLabels(containerLabels map[string]string) string {
	group := containerLabels[labels.ClickhouseGroupLabel]
	if group != "" {
		return group
	}

	return strings.TrimPrefix(containerLabels[labels.VervServiceLabel], labels.ClickhouseNamePrefix)
}

// IsClickhouseContainer requires the exact service label and non-empty AAS marker.
func IsClickhouseContainer(containerLabels map[string]string, serviceName string) bool {
	return serviceName != "" && containerLabels[labels.VervServiceLabel] == serviceName &&
		containerLabels[labels.ClickhouseInstanceLabel] != "" && containerLabels[labels.Sidecar] != "true"
}

func clickhouseUintLabel(containerLabels map[string]string, key string, fallback uint32) uint32 {
	value, err := strconv.ParseUint(containerLabels[key], 10, 32)
	if err != nil || value == 0 {
		return fallback
	}

	return uint32(value)
}

func ValidateClickhouseAdminUsername(username string) error {
	if username == "" {
		return nil
	}

	if !clickhouseAdminUsername.MatchString(username) {
		return rerrors.Wrap(user_errors.ErrClickhouseAdminUserInvalid)
	}

	return nil
}
