package clickhouseaas

import (
	"context"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

type nodeAccess struct {
	client      *clickhouse.Client
	runtime     container_runtime.ContainerRuntime
	user        string
	password    string
	environment string
	summary     container.Summary
	serviceName string
}

func (s *Service) ListDatabases(
	ctx context.Context, instanceName string,
) (*velez_api.ListClickhouseDatabases_Response, error) {
	ctx, cancel := context.WithTimeout(ctx, clickhouseDatabaseOpTimeout)
	defer cancel()

	access, err := s.accessForNode(ctx, instanceName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	infos, err := access.client.ListDatabaseInfo(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing clickhouse databases")
	}

	dbs := make([]*velez_api.ClickhouseDatabase, 0, len(infos))
	for _, info := range infos {
		if !domain.IsClickhouseListedDatabase(info.Name, info.TableCount) {
			continue
		}

		db := &velez_api.ClickhouseDatabase{Name: info.Name, Engine: info.Engine, SizeBytes: info.SizeBytes}

		dbs = append(dbs, db)
	}

	sort.Slice(dbs, func(i, j int) bool { return dbs[i].GetName() < dbs[j].GetName() })

	resp := &velez_api.ListClickhouseDatabases_Response{Databases: dbs, Total: uint32(len(dbs))}

	return resp, nil
}

func (s *Service) CreateDatabase(
	ctx context.Context, req *velez_api.CreateClickhouseDatabase_Request,
) (*velez_api.CreateClickhouseDatabase_Response, error) {
	if req == nil || strings.TrimSpace(req.GetInstanceName()) == "" {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseRequestRequired)
	}

	err := domain.ValidateClickhouseDatabaseManageName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	ctx, cancel := context.WithTimeout(ctx, clickhouseDatabaseOpTimeout)
	defer cancel()

	access, err := s.accessForNode(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	replicated := req.Replicated == nil || req.GetReplicated()
	if !replicated {
		err = access.client.CreateDatabase(ctx, req.GetName(), false)
		if err != nil {
			return nil, rerrors.Wrap(err, "create plain clickhouse database")
		}
	} else {
		members, listErr := access.sameShardMembers(ctx)
		if listErr != nil {
			return nil, rerrors.Wrap(listErr)
		}

		for _, member := range members {
			memberClient := clickhouse.NewExecClient(access.runtime, member.ID, access.user, access.password)

			err = memberClient.CreateDatabase(ctx, req.GetName(), true)
			if err != nil {
				return nil, rerrors.Wrap(err, "create replicated clickhouse database on shard member")
			}
		}
	}

	if strings.TrimSpace(req.GetOwnerService()) != "" {
		bindErr := s.dataStorage.ServiceResources().UpsertResource(
			ctx, strings.TrimSpace(req.GetOwnerService()), access.serviceName, domain.ClickhouseDescriptorName,
		)
		if bindErr != nil {
			log.Ctx(ctx).Warn().Err(bindErr).Msg("error binding clickhouse owner service for database")
		}
	}

	return &velez_api.CreateClickhouseDatabase_Response{}, nil
}

func (s *Service) DeleteDatabase(
	ctx context.Context, req *velez_api.DeleteClickhouseDatabase_Request,
) (*velez_api.DeleteClickhouseDatabase_Response, error) {
	if req == nil || strings.TrimSpace(req.GetInstanceName()) == "" {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseRequestRequired)
	}

	err := domain.ValidateClickhouseDatabaseManageName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	ctx, cancel := context.WithTimeout(ctx, clickhouseDatabaseOpTimeout)
	defer cancel()

	access, err := s.accessForNode(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	engine, err := databaseEngineOnNode(ctx, access.client, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if engine != "Replicated" {
		err = access.client.DeleteDatabase(ctx, req.GetName())
		if err != nil {
			return nil, rerrors.Wrap(err, "delete clickhouse database on target node")
		}

		return &velez_api.DeleteClickhouseDatabase_Response{}, nil
	}

	members, err := access.sameShardMembers(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	for _, member := range members {
		memberClient := clickhouse.NewExecClient(access.runtime, member.ID, access.user, access.password)

		err = memberClient.DeleteDatabase(ctx, req.GetName())
		if err != nil {
			return nil, rerrors.Wrap(err, "delete replicated clickhouse database on shard member")
		}
	}

	return &velez_api.DeleteClickhouseDatabase_Response{}, nil
}

func (s *Service) accessForNode(ctx context.Context, instanceName string) (*nodeAccess, error) {
	ref, err := s.findNode(ctx, instanceName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if ref.summary.State != clickhouseRunningState {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound, "clickhouse container is not running")
	}

	bare := strings.TrimPrefix(ref.serviceName, labels.ClickhouseNamePrefix)

	password, err := s.secrets.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		if rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return nil, rerrors.Wrap(user_errors.ErrClickhouseCredentialsNotFound)
		}

		return nil, rerrors.Wrap(err, "read clickhouse admin password")
	}

	access := &nodeAccess{
		client:      clickhouse.NewExecClient(ref.runtime, ref.summary.ID, ref.user, password),
		runtime:     ref.runtime,
		user:        ref.user,
		password:    password,
		environment: ref.environment,
		summary:     ref.summary,
		serviceName: ref.serviceName,
	}

	return access, nil
}

func (a *nodeAccess) sameShardMembers(ctx context.Context) ([]container.Summary, error) {
	group := domain.ClickhouseGroupFromLabels(a.summary.Labels)
	shard := domain.ClickhouseShardFromLabels(a.summary.Labels)
	listReq := &velez_api.ListSmerds_Request{Environment: a.environment}

	summaries, err := a.runtime.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "list environment containers for same-shard group")
	}

	byID := map[string]container.Summary{a.summary.ID: a.summary}
	for _, summary := range summaries {
		lbl := summary.Labels
		if lbl[labels.ClickhouseInstanceLabel] == "" || lbl[labels.Sidecar] == "true" {
			continue
		}

		if lbl[labels.VervServiceLabel] == a.serviceName {
			continue
		}

		if domain.ClickhouseGroupFromLabels(lbl) == group && domain.ClickhouseShardFromLabels(lbl) == shard &&
			summary.State == clickhouseRunningState {
			byID[summary.ID] = summary
		}
	}

	out := make([]container.Summary, 0, len(byID))
	for _, summary := range byID {
		out = append(out, summary)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Labels[labels.VervServiceLabel] < out[j].Labels[labels.VervServiceLabel]
	})

	return out, nil
}

func databaseEngineOnNode(ctx context.Context, client *clickhouse.Client, name string) (string, error) {
	err := domain.ValidateClickhouseDatabaseName(name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	rows, err := client.Query(ctx, "SELECT engine FROM system.databases WHERE name = '"+name+"'")
	if err != nil {
		return "", rerrors.Wrap(err, "query clickhouse database engine")
	}

	if len(rows) == 0 {
		return "", nil
	}

	return clickhouse.StringValue(rows[0], "engine"), nil
}
