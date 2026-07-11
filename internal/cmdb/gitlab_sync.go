package cmdb

import (
	"context"
	"errors"
	"fmt"
)

type GitLabProjectLister interface {
	ListProjects(context.Context, int, int) (GitLabProjectPage, error)
}

type GitLabProjectSink interface {
	UpsertGitLabProject(context.Context, GitLabProject) error
	CompleteGitLabSync(context.Context, map[int64]struct{}) error
}

type GitLabSyncService struct {
	client   GitLabProjectLister
	sink     GitLabProjectSink
	maxPages int
}

func NewGitLabSyncService(client GitLabProjectLister, sink GitLabProjectSink) *GitLabSyncService {
	return &GitLabSyncService{client: client, sink: sink, maxPages: 1000}
}

func (s *GitLabSyncService) SyncProjects(ctx context.Context) error {
	if s == nil || s.client == nil || s.sink == nil {
		return errors.New("gitlab sync dependencies are required")
	}
	seen := make(map[int64]struct{})
	page := 1
	for count := 0; count < s.maxPages; count++ {
		result, err := s.client.ListProjects(ctx, page, 100)
		if err != nil {
			return fmt.Errorf("list gitlab projects page %d: %w", page, err)
		}
		for _, project := range result.Items {
			if project.ID < 1 {
				return fmt.Errorf("gitlab project on page %d has invalid id", page)
			}
			if err := s.sink.UpsertGitLabProject(ctx, project); err != nil {
				return fmt.Errorf("upsert gitlab project %d: %w", project.ID, err)
			}
			seen[project.ID] = struct{}{}
		}
		if result.NextPage == 0 {
			// Only a complete scan may calculate missing projects in the sink.
			return s.sink.CompleteGitLabSync(ctx, seen)
		}
		if result.NextPage <= page {
			return fmt.Errorf("gitlab pagination did not advance: current=%d next=%d", page, result.NextPage)
		}
		page = result.NextPage
	}
	return errors.New("gitlab sync exceeded max pages")
}
