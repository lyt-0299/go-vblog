package cmdb

import (
	"context"
	"errors"
	"testing"
)

type fakeGitLabLister struct {
	pages map[int]GitLabProjectPage
	errAt int
}

func (f *fakeGitLabLister) ListProjects(_ context.Context, page, _ int) (GitLabProjectPage, error) {
	if page == f.errAt {
		return GitLabProjectPage{}, ErrGitLabRateLimited
	}
	return f.pages[page], nil
}

type fakeGitLabSink struct {
	ids       []int64
	completed bool
}

func (f *fakeGitLabSink) UpsertGitLabProject(_ context.Context, project GitLabProject) error {
	f.ids = append(f.ids, project.ID)
	return nil
}

func (f *fakeGitLabSink) CompleteGitLabSync(_ context.Context, _ map[int64]struct{}) error {
	f.completed = true
	return nil
}

func TestGitLabSyncCompletesOnlyAfterLastPage(t *testing.T) {
	lister := &fakeGitLabLister{pages: map[int]GitLabProjectPage{
		1: {Items: []GitLabProject{{ID: 7}}, NextPage: 2},
		2: {Items: []GitLabProject{{ID: 8}}},
	}}
	sink := &fakeGitLabSink{}
	if err := NewGitLabSyncService(lister, sink).SyncProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !sink.completed || len(sink.ids) != 2 {
		t.Fatalf("ids=%v completed=%v", sink.ids, sink.completed)
	}
}

func TestGitLabSyncDoesNotCompleteAfterRateLimit(t *testing.T) {
	lister := &fakeGitLabLister{errAt: 2, pages: map[int]GitLabProjectPage{
		1: {Items: []GitLabProject{{ID: 7}}, NextPage: 2},
	}}
	sink := &fakeGitLabSink{}
	err := NewGitLabSyncService(lister, sink).SyncProjects(context.Background())
	if !errors.Is(err, ErrGitLabRateLimited) || sink.completed {
		t.Fatalf("err=%v completed=%v", err, sink.completed)
	}
}
