package onboarding

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	singleNodeName = "VelezSingleNode"
	allNodesLimit  = 1<<31 - 1
)

type Service struct {
	storage DiscoveryStorage
	scanner CandidateScanner
	engine  jobs.Engine
}

type DiscoveryStorage interface {
	Nodes() storage.NodesStorage
	IsStatefull() bool
}

type CandidateScanner interface {
	Scan(ctx context.Context, nodeName string) ([]container_manager.OnboardingCandidate, error)
}

func New(dataStorage DiscoveryStorage, scanner CandidateScanner, engine jobs.Engine) *Service {
	return &Service{storage: dataStorage, scanner: scanner, engine: engine}
}

func (s *Service) ListOnboardingCandidates(ctx context.Context) ([]*velez_api.OnboardingCandidate, error) {
	var candidates [][]container_manager.OnboardingCandidate

	if s.storage.IsStatefull() {
		found, err := s.discoverCluster(ctx)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		candidates = found
	} else {
		found, err := s.scanner.Scan(ctx, singleNodeName)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		candidates = append(candidates, found)
	}

	err := ctx.Err()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return mergeCandidates(candidates), nil
}

func (s *Service) discoverCluster(ctx context.Context) ([][]container_manager.OnboardingCandidate, error) {
	req := domain.ListNodesReq{Paging: domain.Paging{Limit: allNodesLimit}}

	list, err := s.storage.Nodes().List(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing cluster nodes for onboarding")
	}

	slices.SortFunc(list.Nodes, func(a, b domain.NodeBaseInfo) int {
		return strings.Compare(a.Name, b.Name)
	})

	results := make([][]container_manager.OnboardingCandidate, len(list.Nodes))

	var watches sync.WaitGroup

	for index, node := range list.Nodes {
		watches.Add(1)

		go func() {
			defer watches.Done()

			results[index] = s.discoverNode(ctx, node.Name)
		}()
	}

	watches.Wait()

	return results, nil
}

func (s *Service) discoverNode(ctx context.Context, nodeName string) []container_manager.OnboardingCandidate {
	watchCtx, cancel := context.WithTimeout(ctx, jobs.OnboardingDiscoveryTimeout)
	defer cancel()

	payload := &jobs.DiscoverOnboardingCandidatesPayload{NodeName: nodeName}
	action := jobs.DiscoverOnboardingCandidatesAction

	// One in-flight scan per node lets concurrent callers share the work and
	// avoids queuing more tasks for an offline node on every refresh.
	task, err := s.engine.Enqueue(watchCtx, nodeName, action, payload)
	if err != nil {
		return nil
	}

	for update := range s.engine.WatchAfter(watchCtx, nodeName, action, task.ID-1) {
		if update.Status == tasks_queries.VelezTaskStatusDONE && update.Context.Valid {
			var result jobs.DiscoverOnboardingCandidatesPayload

			err = json.Unmarshal(update.Context.RawMessage, &result)
			if err == nil {
				return result.Candidates
			}
		}
	}

	return nil
}

type containerKey [2]string

func mergeCandidates(results [][]container_manager.OnboardingCandidate) []*velez_api.OnboardingCandidate {
	seen := make(map[containerKey]bool)

	var out []*velez_api.OnboardingCandidate

	for _, candidates := range results {
		for _, candidate := range candidates {
			key := containerKey{candidate.Daemon, candidate.Container.GetContainerId()}
			if seen[key] {
				continue
			}

			seen[key] = true

			out = append(out, candidate.Container)
		}
	}

	slices.SortFunc(out, compareCandidates)

	return out
}

func compareCandidates(a, b *velez_api.OnboardingCandidate) int {
	if order := strings.Compare(a.GetNodeName(), b.GetNodeName()); order != 0 {
		return order
	}

	if order := strings.Compare(a.GetEnvironment(), b.GetEnvironment()); order != 0 {
		return order
	}

	if order := strings.Compare(a.GetContainerName(), b.GetContainerName()); order != 0 {
		return order
	}

	return strings.Compare(a.GetContainerId(), b.GetContainerId())
}
