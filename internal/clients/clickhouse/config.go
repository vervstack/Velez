package clickhouse

import (
	"encoding/xml"
	"sort"
	"strconv"

	"go.redsock.ru/rerrors"
)

const (
	keeperClientPort   = 9181
	interserverPort    = 9009
	keeperRaftPort     = 9234
	loopbackHost       = "127.0.0.1"
	operationTimeoutMs = 10000
	sessionTimeoutMs   = 30000
)

// Member describes the peer-reachable endpoints of a ClickHouse node.
type Member struct {
	KeeperId        uint32
	Shard           uint32
	Replica         string
	Host            string
	NativePort      uint16
	InterserverPort uint16
	KeeperHost      string
	KeeperPort      uint16
	RaftHost        string
	RaftPort        uint16
}

type endpoint struct {
	Host string `xml:"host"`
	Port uint16 `xml:"port"`
}

type raftServer struct {
	Id       uint32 `xml:"id"`
	Hostname string `xml:"hostname"`
	Port     uint16 `xml:"port"`
}

type replicaConfig struct {
	Host            string `xml:"host"`
	Port            uint16 `xml:"port"`
	User            string `xml:"user"`
	Password        string `xml:"password"`
	InterserverPort uint16 `xml:"interserver_http_port"`
}

type shardConfig struct {
	Shard    uint32          `xml:"-"`
	Replicas []replicaConfig `xml:"replica"`
}

type keeperSettings struct {
	OperationTimeout uint32 `xml:"operation_timeout_ms"`
	SessionTimeout   uint32 `xml:"session_timeout_ms"`
	LogLevel         string `xml:"raft_logs_level"`
}

type keeperConfig struct {
	Port                  uint16         `xml:"tcp_port"`
	Id                    uint32         `xml:"server_id"`
	EnableReconfiguration bool           `xml:"enable_reconfiguration"`
	LogPath               string         `xml:"log_storage_path"`
	SnapshotPath          string         `xml:"snapshot_storage_path"`
	Settings              keeperSettings `xml:"coordination_settings"`
	Servers               []raftServer   `xml:"raft_configuration>server"`
}

type macrosConfig struct {
	Shard   string `xml:"shard"`
	Replica string `xml:"replica"`
}

type configuration struct {
	XMLName         xml.Name      `xml:"clickhouse"`
	ListenHost      string        `xml:"listen_host"`
	InterserverHost string        `xml:"interserver_http_host"`
	InterserverPort uint16        `xml:"interserver_http_port"`
	Keeper          keeperConfig  `xml:"keeper_server"`
	ZooKeeper       []endpoint    `xml:"zookeeper>node"`
	Shards          []shardConfig `xml:"remote_servers>default>shard"`
	Macros          macrosConfig  `xml:"macros"`
}

// RenderConfig produces a deterministic Keeper and cluster XML configuration.
// The members slice is copied before sorting so callers retain ownership.
func RenderConfig(self Member, members []Member, username, password string) ([]byte, error) {
	ordered := append([]Member(nil), members...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Shard != ordered[j].Shard {
			return ordered[i].Shard < ordered[j].Shard
		}

		if ordered[i].Replica != ordered[j].Replica {
			return ordered[i].Replica < ordered[j].Replica
		}

		return ordered[i].KeeperId < ordered[j].KeeperId
	})

	keeperPort := self.KeeperPort
	if keeperPort == 0 {
		keeperPort = keeperClientPort
	}

	isInterserverPort := self.InterserverPort
	if isInterserverPort == 0 {
		isInterserverPort = interserverPort
	}

	config := configuration{
		ListenHost:      "0.0.0.0",
		InterserverHost: self.Host,
		InterserverPort: isInterserverPort,
		Macros: macrosConfig{
			Shard:   strconv.FormatUint(uint64(self.Shard), 10),
			Replica: self.Replica,
		},
	}

	config.Keeper.Port = keeperPort
	config.Keeper.Id = self.KeeperId
	config.Keeper.EnableReconfiguration = true
	config.Keeper.LogPath = "/var/lib/clickhouse/coordination/logs"
	config.Keeper.SnapshotPath = "/var/lib/clickhouse/coordination/snapshots"
	config.Keeper.Settings = keeperSettings{
		OperationTimeout: operationTimeoutMs,
		SessionTimeout:   sessionTimeoutMs,
		LogLevel:         "warning",
	}

	if username == "" {
		username = "default"
	}

	config.ZooKeeper = append(config.ZooKeeper, endpoint{Host: loopbackHost, Port: keeperPort})

	seenZooKeeper := map[string]bool{endpointKey(loopbackHost, keeperPort): true}

	for _, member := range ordered {
		server := raftServer{Id: member.KeeperId, Hostname: member.RaftHost, Port: raftPortOrDefault(member.RaftPort)}

		config.Keeper.Servers = append(config.Keeper.Servers, server)

		if member.KeeperId != self.KeeperId && member.KeeperHost != "" {
			memberKeeperPort := member.KeeperPort
			if memberKeeperPort == 0 {
				memberKeeperPort = keeperClientPort
			}

			key := endpointKey(member.KeeperHost, memberKeeperPort)
			if !seenZooKeeper[key] {
				seenZooKeeper[key] = true

				config.ZooKeeper = append(config.ZooKeeper, endpoint{Host: member.KeeperHost, Port: memberKeeperPort})
			}
		}

		memberShard := member.Shard
		if memberShard == 0 {
			memberShard = 1
		}

		if len(config.Shards) == 0 || config.Shards[len(config.Shards)-1].Shard != memberShard {
			config.Shards = append(config.Shards, shardConfig{Shard: memberShard})
		}

		replica := replicaConfig{
			Host:            member.Host,
			Port:            member.NativePort,
			User:            username,
			Password:        password,
			InterserverPort: interserverPortOrDefault(member.InterserverPort),
		}

		last := len(config.Shards) - 1

		config.Shards[last].Replicas = append(config.Shards[last].Replicas, replica)
	}

	sort.Slice(config.Keeper.Servers, func(i, j int) bool {
		return config.Keeper.Servers[i].Id < config.Keeper.Servers[j].Id
	})

	result, err := xml.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, rerrors.Wrap(err, "marshal clickhouse xml config")
	}

	return append([]byte(xml.Header), result...), nil
}

func raftPortOrDefault(port uint16) uint16 {
	if port == 0 {
		return keeperRaftPort
	}

	return port
}

func interserverPortOrDefault(port uint16) uint16 {
	if port == 0 {
		return interserverPort
	}

	return port
}

func endpointKey(host string, port uint16) string {
	return host + ":" + strconv.FormatUint(uint64(port), 10)
}
