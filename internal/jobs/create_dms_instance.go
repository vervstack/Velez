package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/dms"
)

const (
	CreateDmsInstanceAction = "create_dms_instance"
)

type createDmsInstanceHandler struct{ service *dms.Service }

func NewCreateDmsInstanceHandler(service *dms.Service) TaskHandler {
	return &createDmsInstanceHandler{service: service}
}
func (h *createDmsInstanceHandler) Action() string { return CreateDmsInstanceAction }
func (h *createDmsInstanceHandler) NewContext() TaskContext {
	return &pb.CreateDmsInstanceTaskPayload{}
}
func (h *createDmsInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*pb.CreateDmsInstanceTaskPayload)
	if !ok {
		panic("create_dms_instance: mismatched task context")
	}

	return []NamedJob{{Name: "create_instance", Job: &createDmsInstanceJob{service: h.service, payload: payload}}}
}

type createDmsInstanceJob struct {
	service *dms.Service
	payload *pb.CreateDmsInstanceTaskPayload
}

func (j *createDmsInstanceJob) Do(ctx context.Context) error {
	_, err := j.service.CreateInstance(ctx, j.payload.GetName(), j.payload.GetEngineType(), j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
