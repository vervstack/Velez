package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/dms"
)

const (
	DropDmsInstanceAction = "drop_dms_instance"
)

type dropDmsInstanceHandler struct{ service *dms.Service }

func NewDropDmsInstanceHandler(service *dms.Service) TaskHandler {
	return &dropDmsInstanceHandler{service: service}
}
func (h *dropDmsInstanceHandler) Action() string          { return DropDmsInstanceAction }
func (h *dropDmsInstanceHandler) NewContext() TaskContext { return &pb.DropDmsInstanceTaskPayload{} }
func (h *dropDmsInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*pb.DropDmsInstanceTaskPayload)
	if !ok {
		panic("drop_dms_instance: mismatched task context")
	}

	return []NamedJob{{Name: "drop_instance", Job: &dropDmsInstanceJob{service: h.service, name: payload.GetName()}}}
}

type dropDmsInstanceJob struct {
	service *dms.Service
	name    string
}

func (j *dropDmsInstanceJob) Do(ctx context.Context) error {
	err := j.service.DropInstance(ctx, j.name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
