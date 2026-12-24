package dms_api_impl

import (
	"context"
	"net/http"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/dms"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	watchTimeout = 60 * time.Second
)

type Impl struct {
	pb.UnimplementedDmsAPIServer

	dms        *dms.Service
	jobsEngine jobs.Engine
}

func New(dmsSvc *dms.Service, jobsEngine jobs.Engine) *Impl {
	return &Impl{dms: dmsSvc, jobsEngine: jobsEngine}
}
func (i *Impl) Register(server grpc.ServiceRegistrar) { pb.RegisterDmsAPIServer(server, i) }
func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := pb.RegisterDmsAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering grpc2http handler")
	}

	return "/api/dms/", mux
}
func (i *Impl) CreateDmsInstance(
	ctx context.Context,
	req *pb.CreateDmsInstance_Request,
) (*pb.CreateDmsInstance_Response, error) {
	payload := &pb.CreateDmsInstanceTaskPayload{
		Name: req.GetName(), EngineType: req.GetEngineType(), Environment: req.GetEnvironment(),
	}

	err := i.wait(ctx, req.GetName(), jobs.CreateDmsInstanceAction, payload)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.CreateDmsInstance_Response{}

	return response, nil
}
func (i *Impl) DropDmsInstance(
	ctx context.Context,
	req *pb.DropDmsInstance_Request,
) (*pb.DropDmsInstance_Response, error) {
	payload := &pb.DropDmsInstanceTaskPayload{Name: req.GetName()}

	err := i.wait(ctx, req.GetName(), jobs.DropDmsInstanceAction, payload)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.DropDmsInstance_Response{}

	return response, nil
}
func instance(v domain.DmsInstance) *pb.DmsInstance {
	return &pb.DmsInstance{
		Name: v.Name, EngineType: v.EngineType, ServiceKey: v.ServiceKey,
		Environment: v.Environment, CreatedAt: timestamppb.New(v.CreatedAt),
	}
}
func token(v domain.DmsTokenMeta) *pb.DmsTokenMeta {
	return &pb.DmsTokenMeta{
		Id: v.ID, MaskedPreview: v.MaskedPreview, Label: v.Label, CreatedAt: timestamppb.New(v.CreatedAt),
	}
}
func zone(v domain.DmsZone) *pb.DmsZone {
	return &pb.DmsZone{Id: v.ID, Name: v.Name, Account: v.Account, TokenId: v.TokenID}
}
func record(v domain.DnsRecord) *pb.DnsRecord {
	return &pb.DnsRecord{
		Id: v.ID, ZoneId: v.ZoneID, Type: v.Type, Name: v.Name, Content: v.Content, Ttl: v.TTL, Proxied: v.Proxied,
	}
}
func (i *Impl) ListDmsInstances(
	ctx context.Context,
	req *pb.ListDmsInstances_Request,
) (*pb.ListDmsInstances_Response, error) {
	value, err := i.dms.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	values := make([]*pb.DmsInstance, 0, len(value))
	for _, item := range value {
		values = append(values, instance(item))
	}

	response := &pb.ListDmsInstances_Response{Instances: values}

	return response, nil
}
func (i *Impl) GetDmsInstance(
	ctx context.Context,
	req *pb.GetDmsInstance_Request,
) (*pb.GetDmsInstance_Response, error) {
	value, err := i.dms.GetInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.GetDmsInstance_Response{Instance: instance(value)}

	return response, nil
}
func (i *Impl) ListDmsTokens(
	ctx context.Context,
	req *pb.ListDmsTokens_Request,
) (*pb.ListDmsTokens_Response, error) {
	value, err := i.dms.ListTokens(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	values := make([]*pb.DmsTokenMeta, 0, len(value))
	for _, item := range value {
		values = append(values, token(item))
	}

	response := &pb.ListDmsTokens_Response{Tokens: values}

	return response, nil
}
func (i *Impl) GetDmsTokenCredentials(
	ctx context.Context,
	req *pb.GetDmsTokenCredentials_Request,
) (*pb.GetDmsTokenCredentials_Response, error) {
	value, err := i.dms.GetTokenCredentials(ctx, req.GetInstanceName(), req.GetTokenId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.GetDmsTokenCredentials_Response{Token: value}

	return response, nil
}
func (i *Impl) ListDmsZones(
	ctx context.Context,
	req *pb.ListDmsZones_Request,
) (*pb.ListDmsZones_Response, error) {
	value, err := i.dms.ListZones(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	values := make([]*pb.DmsZone, 0, len(value))
	for _, item := range value {
		values = append(values, zone(item))
	}

	response := &pb.ListDmsZones_Response{Zones: values}

	return response, nil
}
func (i *Impl) ListDmsRecords(
	ctx context.Context,
	req *pb.ListDmsRecords_Request,
) (*pb.ListDmsRecords_Response, error) {
	value, err := i.dms.ListRecords(ctx, req.GetInstanceName(), req.GetZoneId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	values := make([]*pb.DnsRecord, 0, len(value))
	for _, item := range value {
		values = append(values, record(item))
	}

	response := &pb.ListDmsRecords_Response{Records: values}

	return response, nil
}
func (i *Impl) AssignDmsDomain(
	ctx context.Context,
	req *pb.AssignDmsDomain_Request,
) (*pb.AssignDmsDomain_Response, error) {
	value, err := i.dms.AssignDomain(
		ctx, req.GetInstanceName(), req.GetZoneId(), req.GetName(), req.GetTargetIp(), req.GetProxied(),
	)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.AssignDmsDomain_Response{Record: record(value)}

	return response, nil
}
func (i *Impl) PingDmsToken(
	ctx context.Context,
	req *pb.PingDmsToken_Request,
) (*pb.PingDmsToken_Response, error) {
	zones, err := i.dms.PingToken(ctx, req.GetEngineType(), req.GetToken())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	values := make([]*pb.DmsZone, 0, len(zones))
	for _, item := range zones {
		values = append(values, zone(item))
	}

	response := &pb.PingDmsToken_Response{Zones: values}

	return response, nil
}
func (i *Impl) AddDmsToken(
	ctx context.Context,
	req *pb.AddDmsToken_Request,
) (*pb.AddDmsToken_Response, error) {
	meta, zones, err := i.dms.AddToken(ctx, req.GetInstanceName(), req.GetEngineType(), req.GetToken(), req.GetLabel())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	values := make([]*pb.DmsZone, 0, len(zones))
	for _, item := range zones {
		values = append(values, zone(item))
	}

	response := &pb.AddDmsToken_Response{Token: token(meta), Zones: values}

	return response, nil
}
func (i *Impl) DeleteDmsToken(
	ctx context.Context,
	req *pb.DeleteDmsToken_Request,
) (*pb.DeleteDmsToken_Response, error) {
	err := i.dms.DeleteToken(ctx, req.GetInstanceName(), req.GetTokenId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.DeleteDmsToken_Response{}

	return response, nil
}
func (i *Impl) DeleteDmsRecord(
	ctx context.Context,
	req *pb.DeleteDmsRecord_Request,
) (*pb.DeleteDmsRecord_Response, error) {
	err := i.dms.DeleteRecord(ctx, req.GetInstanceName(), req.GetZoneId(), req.GetRecordId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.DeleteDmsRecord_Response{}

	return response, nil
}
func (i *Impl) CreateDmsRecord(
	ctx context.Context,
	req *pb.CreateDmsRecord_Request,
) (*pb.CreateDmsRecord_Response, error) {
	input := domain.DnsRecord{
		ZoneID: req.GetZoneId(), Type: req.GetType(), Name: req.GetName(),
		Content: req.GetContent(), TTL: req.GetTtl(), Proxied: req.GetProxied(),
	}

	value, err := i.dms.CreateRecord(ctx, req.GetInstanceName(), input)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.CreateDmsRecord_Response{Record: record(value)}

	return response, nil
}
func (i *Impl) UpdateDmsRecord(
	ctx context.Context,
	req *pb.UpdateDmsRecord_Request,
) (*pb.UpdateDmsRecord_Response, error) {
	input := domain.DnsRecord{
		ID: req.GetRecordId(), ZoneID: req.GetZoneId(), Type: req.GetType(), Name: req.GetName(),
		Content: req.GetContent(), TTL: req.GetTtl(), Proxied: req.GetProxied(),
	}

	value, err := i.dms.UpdateRecord(ctx, req.GetInstanceName(), input)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.UpdateDmsRecord_Response{Record: record(value)}

	return response, nil
}

func (i *Impl) wait(ctx context.Context, name, action string, payload jobs.TaskContext) error {
	_, err := i.jobsEngine.Enqueue(ctx, name, action, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	watchCtx, cancel := context.WithTimeout(ctx, watchTimeout)

	defer cancel()

	var finalTask tasks_queries.VelezTask

	for task := range i.jobsEngine.Watch(watchCtx, name, action) {
		finalTask = task
	}

	if finalTask.Status == tasks_queries.VelezTaskStatusFAILED {
		return rerrors.Wrap(user_errors.ErrTaskFailed, finalTask.Error.String)
	}

	if finalTask.Status != tasks_queries.VelezTaskStatusDONE {
		err = watchCtx.Err()
		if err != nil {
			return rerrors.Wrap(err)
		}

		return rerrors.Wrap(user_errors.ErrTaskFailed)
	}

	return nil
}
