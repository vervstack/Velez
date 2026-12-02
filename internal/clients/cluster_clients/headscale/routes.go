package headscale

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/utils/common"
)

const (
	ipv4DefaultRoute = "0.0.0.0/0"
	ipv6DefaultRoute = "::/0"
)

func (s *Client) ListRoutes(ctx context.Context) ([]domain.VcnRoute, error) {
	nodes, err := s.listNodes(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var routes []domain.VcnRoute

	for _, node := range nodes {
		prefixes := slices.Concat(node.AvailableRoutes, node.ApprovedRoutes)
		slices.Sort(prefixes)

		for _, prefix := range slices.Compact(prefixes) {
			route := domain.VcnRoute{
				Id:           node.Id.String() + ":" + prefix,
				Prefix:       prefix,
				IsAdvertised: slices.Contains(node.AvailableRoutes, prefix),
				IsEnabled:    slices.Contains(node.ApprovedRoutes, prefix),
				NodeId:       node.Id.String(),
				NodeName:     node.displayName(),
			}

			routes = append(routes, route)
		}
	}

	return routes, nil
}

func (s *Client) SetRouteEnabled(ctx context.Context, routeId string, enabled bool) error {
	nodeId, prefix, _ := strings.Cut(routeId, ":")
	id, idErr := strconv.ParseUint(nodeId, 10, 64)
	parsed, prefixErr := netip.ParsePrefix(prefix)

	if idErr != nil || id == 0 || prefixErr != nil {
		return rerrors.Wrap(user_errors.ErrVcnInvalidRouteId)
	}

	return s.setRouteApproval(ctx, strconv.FormatUint(id, 10), parsed.String(), enabled)
}

// Headscale 0.27 stores approvals on the node. The node owns its advertisements.
func (s *Client) DeleteRoute(ctx context.Context, routeId string) error {
	return s.SetRouteEnabled(ctx, routeId, false)
}

func (s *Client) setRouteApproval(ctx context.Context, nodeId, prefix string, enabled bool) error {
	uri := nodeURI + "/" + nodeId

	node, err := s.getRouteNode(ctx, uri)
	if err != nil {
		return rerrors.Wrap(err)
	}

	isApproved := slices.Contains(node.ApprovedRoutes, prefix)
	if !isApproved && !slices.Contains(node.AvailableRoutes, prefix) {
		return rerrors.Wrap(user_errors.ErrVcnRouteNotFound)
	}

	if isApproved == enabled {
		return nil
	}

	approved := node.ApprovedRoutes
	if enabled {
		approved = append(approved, prefix)
	} else {
		approved = slices.DeleteFunc(approved, func(route string) bool {
			// Headscale approves both default routes together when either one is sent.
			return route == prefix || isDefaultRoute(prefix) && isDefaultRoute(route)
		})
	}

	req := struct {
		Routes []string `json:"routes"`
	}{Routes: approved}

	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := s.doAPIRequest(ctx, http.MethodPost, uri+"/approve_routes", req)
	if err != nil {
		return rerrors.Wrap(err, "error updating Headscale route approvals")
	}

	defer common.CloseWithLog(resp.Body.Close, "approve routes response body")

	if resp.StatusCode != http.StatusOK {
		return s.handleError(resp)
	}

	return nil
}

func (s *Client) getRouteNode(ctx context.Context, uri string) (nodeResponse, error) {
	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := s.doAPIRequest(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return nodeResponse{}, rerrors.Wrap(err, "error getting Headscale route node")
	}

	defer common.CloseWithLog(resp.Body.Close, "get route node response body")

	if resp.StatusCode != http.StatusOK {
		return nodeResponse{}, s.handleError(resp)
	}

	var result struct {
		Node nodeResponse `json:"node"`
	}

	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return nodeResponse{}, rerrors.Wrap(err, "error decoding Headscale route node")
	}

	return result.Node, nil
}

func isDefaultRoute(prefix string) bool {
	return prefix == ipv4DefaultRoute || prefix == ipv6DefaultRoute
}
