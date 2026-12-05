package containers

import (
	"context"
	"encoding/json"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
)

func ListByNode(
	ctx context.Context, store storage.ContainersStorage, nodeId int32, environment string,
) ([]containers_queries.ListContainersByNodeEnvironmentRow, error) {
	rows, err := store.ListContainersByNodeEnvironment(ctx, containers_queries.ListContainersByNodeEnvironmentParams{
		NodeID: nodeId, Environment: environment,
	})
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return rows, nil
}

func Specification(row containers_queries.ListContainersByNodeEnvironmentRow) (*velez_api.CreateSmerd_Request, error) {
	if !row.VervPayload.Valid {
		return nil, nil
	}

	request := &velez_api.CreateSmerd_Request{}

	err := json.Unmarshal(row.VervPayload.RawMessage, request)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding observed container specification")
	}

	return request, nil
}
