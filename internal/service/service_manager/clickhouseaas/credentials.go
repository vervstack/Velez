package clickhouseaas

import (
	"context"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/metadata"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (s *Service) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetClickhouseInstanceCredentials_Response, error) {
	ref, err := s.findNode(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	bare := strings.TrimPrefix(ref.serviceName, labels.ClickhouseNamePrefix)

	password, err := s.secrets.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		if rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return nil, rerrors.Wrap(user_errors.ErrClickhouseCredentialsNotFound)
		}

		return nil, rerrors.Wrap(err, "error reading clickhouse admin password")
	}

	httpPortStr := strconv.FormatUint(uint64(domain.ClickhouseHTTPPort), 10)
	nativePortStr := strconv.FormatUint(uint64(domain.ClickhouseNativePort), 10)
	internalURL := "http://" + net.JoinHostPort(ref.serviceName, httpPortStr)
	internalTCP := net.JoinHostPort(ref.serviceName, nativePortStr)

	webBase := internalURL

	resp := &velez_api.GetClickhouseInstanceCredentials_Response{
		AdminUsername:       ref.user,
		AdminPassword:       password,
		InternalHttpUrl:     internalURL,
		InternalTcpEndpoint: internalTCP,
		Group:               domain.ClickhouseGroupFromLabels(ref.summary.Labels),
		Shard:               domain.ClickhouseShardFromLabels(ref.summary.Labels),
		Replica:             replicaLabelOf(ref.summary.Labels, ref.serviceName),
	}

	if publicHttpPort, ok := publicHostPortOf(ref.summary, domain.ClickhouseHTTPPort); ok {
		host := s.publishedHost(ctx, ref.environment)
		if host != "" {
			external := "http://" + net.JoinHostPort(host, strconv.FormatUint(uint64(publicHttpPort), 10))

			resp.ExternalHttpUrl = &external
			webBase = external
		}
	}

	if publicNativePort, ok := publicHostPortOf(ref.summary, domain.ClickhouseNativePort); ok {
		host := s.publishedHost(ctx, ref.environment)
		if host != "" {
			externalTCP := net.JoinHostPort(host, strconv.FormatUint(uint64(publicNativePort), 10))

			resp.ExternalTcpEndpoint = &externalTCP
		}
	}

	webURL := webBase + "/play"

	resp.WebUiUrl = &webURL

	s.applyVpnCredentials(ctx, ref, resp)

	return resp, nil
}

func (s *Service) publishedHost(ctx context.Context, envName string) string {
	env, err := environments.Resolve(ctx, s.dataStorage.Environments(), envName)
	if err == nil {
		host := env.PublishedHost("")
		if host != "" {
			return host
		}
	}

	md, _ := metadata.FromIncomingContext(ctx)
	for _, key := range []string{"x-forwarded-host", ":authority"} {
		values := md.Get(key)
		if len(values) == 0 {
			continue
		}

		host := strings.TrimSpace(values[0])

		parsedHost, _, splitErr := net.SplitHostPort(host)
		if splitErr == nil {
			return parsedHost
		}

		return strings.Trim(host, "[]")
	}

	return ""
}

func (s *Service) applyVpnCredentials(
	ctx context.Context, ref nodeRef, resp *velez_api.GetClickhouseInstanceCredentials_Response,
) {
	if s.vcnNodes == nil {
		return
	}

	sidecarName := ref.serviceName + "-" + patterns.TailscaleSidecarSuffix

	for _, summary := range mustListSummaries(ctx, ref) {
		lbl := summary.Labels
		if lbl[labels.VervServiceLabel] != ref.serviceName || lbl[labels.Sidecar] != "true" {
			continue
		}

		isNamedSidecar := false

		for _, name := range summary.Names {
			if strings.TrimPrefix(name, "/") == sidecarName {
				isNamedSidecar = true

				break
			}
		}

		if !isNamedSidecar {
			continue
		}

		hostname := strings.ReplaceAll(sidecarName, "_", "-")

		nodes, listErr := s.vcnNodes.ListNodes(ctx)
		if listErr != nil {
			return
		}

		ip := vpnIpv4FromList(nodes, hostname)
		if ip != "" {
			vpnURL := "http://" + net.JoinHostPort(ip, strconv.FormatUint(uint64(domain.ClickhouseHTTPPort), 10))

			resp.VpnHttpUrl = &vpnURL
		}

		return
	}
}

func mustListSummaries(ctx context.Context, ref nodeRef) []container.Summary {
	summaries, err := ref.runtime.ListContainers(ctx, listByServiceLabelReq(ref))
	if err != nil {
		return nil
	}

	return summaries
}

func vpnIpv4FromList(nodes []domain.VcnNode, hostname string) string {
	for _, node := range nodes {
		if node.Name != hostname {
			continue
		}

		for _, address := range node.IpAddresses {
			ip := net.ParseIP(address)
			if ip != nil && ip.To4() != nil {
				return ip.To4().String()
			}
		}
	}

	return ""
}

func (s *Service) GetTopology(ctx context.Context, name string) (*velez_api.GetClickhouseTopology_Response, error) {
	ref, err := s.findNode(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	group := domain.ClickhouseGroupFromLabels(ref.summary.Labels)

	refs, err := s.discoverNodes(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	shardsByNum := make(map[uint32][]*velez_api.ClickhouseReplicaInfo)
	keeperSet := make(map[uint32]bool)

	for _, memberRef := range refs {
		if domain.ClickhouseGroupFromLabels(memberRef.summary.Labels) != group {
			continue
		}

		shardNum := domain.ClickhouseShardFromLabels(memberRef.summary.Labels)

		shardsByNum[shardNum] = append(shardsByNum[shardNum], replicaInfoOf(memberRef))
		keeperSet[domain.ClickhouseKeeperIdFromLabels(memberRef.summary.Labels)] = true
	}

	shardNums := make([]uint32, 0, len(shardsByNum))
	for num := range shardsByNum {
		shardNums = append(shardNums, num)
	}

	slices.Sort(shardNums)

	shards := make([]*velez_api.ClickhouseShardInfo, 0, len(shardNums))
	for _, num := range shardNums {
		replicas := shardsByNum[num]
		sort.Slice(replicas, func(i, j int) bool {
			return replicas[i].GetReplicaName() < replicas[j].GetReplicaName()
		})

		shardInfo := &velez_api.ClickhouseShardInfo{Shard: num, Replicas: replicas}

		shards = append(shards, shardInfo)
	}

	keeperIds := make([]uint32, 0, len(keeperSet))
	for id := range keeperSet {
		keeperIds = append(keeperIds, id)
	}

	slices.Sort(keeperIds)

	resp := &velez_api.GetClickhouseTopology_Response{
		Group:           group,
		Shards:          shards,
		KeeperServerIds: keeperIds,
	}

	return resp, nil
}

func replicaInfoOf(ref nodeRef) *velez_api.ClickhouseReplicaInfo {
	nativeEndpoint := memberNativeEndpoint(ref.summary)
	httpEndpoint := memberHttpEndpoint(ref.summary)

	info := &velez_api.ClickhouseReplicaInfo{
		Name:           ref.serviceName,
		ReplicaName:    replicaLabelOf(ref.summary.Labels, ref.serviceName),
		NativeEndpoint: nativeEndpoint,
		HttpEndpoint:   httpEndpoint,
		Status:         ref.summary.State,
	}

	return info
}

func memberNativeEndpoint(summary container.Summary) string {
	host := summary.Labels[labels.ClickhouseReachableHostLabel]
	port := domain.ClickhouseNativePort

	if host != "" {
		if published, ok := publicHostPortOf(summary, domain.ClickhouseNativePort); ok {
			port = published
		}
	} else {
		host = summary.Labels[labels.VervServiceLabel]
	}

	return net.JoinHostPort(host, strconv.FormatUint(uint64(port), 10))
}

func memberHttpEndpoint(summary container.Summary) string {
	host := summary.Labels[labels.VervServiceLabel]
	port := domain.ClickhouseHTTPPort

	if publicPort, ok := publicHostPortOf(summary, domain.ClickhouseHTTPPort); ok {
		port = publicPort
	}

	return "http://" + net.JoinHostPort(host, strconv.FormatUint(uint64(port), 10))
}

func listByServiceLabelReq(ref nodeRef) *velez_api.ListSmerds_Request {
	labelFilter := map[string]string{labels.VervServiceLabel: ref.serviceName}

	return &velez_api.ListSmerds_Request{Environment: ref.environment, Label: labelFilter}
}
