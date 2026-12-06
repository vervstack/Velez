package headscale

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/utils/common"
)

type nodeResponse struct {
	Id              json.Number `json:"id"`
	Name            string      `json:"name"`
	GivenName       string      `json:"givenName"`
	IpAddresses     []string    `json:"ipAddresses"`
	IsOnline        bool        `json:"online"`
	AvailableRoutes []string    `json:"availableRoutes"`
	ApprovedRoutes  []string    `json:"approvedRoutes"`
	User            struct {
		Id   json.Number `json:"id"`
		Name string      `json:"name"`
	} `json:"user"`
}

type listNodesResponse struct {
	Nodes []nodeResponse `json:"nodes"`
}

func (s *Client) ListNodes(ctx context.Context) ([]domain.VcnNode, error) {
	nodesResp, err := s.listNodes(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	nodes := make([]domain.VcnNode, len(nodesResp))
	for i, node := range nodesResp {
		nodes[i] = domain.VcnNode{
			Id:          node.Id.String(),
			Name:        node.displayName(),
			IpAddresses: node.IpAddresses,
			IsOnline:    node.IsOnline,
			UserId:      node.User.Id.String(),
			UserName:    node.User.Name,
		}
	}

	return nodes, nil
}

func (n nodeResponse) displayName() string {
	if n.GivenName != "" {
		return n.GivenName
	}

	return n.Name
}

func (s *Client) listNodes(ctx context.Context) ([]nodeResponse, error) {
	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := s.doAPIRequest(ctx, http.MethodGet, nodeURI, nil)
	if err != nil {
		return nil, rerrors.Wrap(err, "error executing request")
	}

	defer common.CloseWithLog(resp.Body.Close, "list nodes response body")

	if resp.StatusCode == http.StatusOK {
		nodesResp := listNodesResponse{}

		err = json.NewDecoder(resp.Body).Decode(&nodesResp)
		if err != nil {
			return nil, rerrors.Wrap(err, "error decoding response")
		}

		return nodesResp.Nodes, nil
	}

	return nil, rerrors.Wrap(
		user_errors.ErrHeadscaleUnexpectedStatus,
		fmt.Sprintf("listing nodes, got status: %d", resp.StatusCode),
	)
}
