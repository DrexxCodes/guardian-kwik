package jsonstore

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func TestProjectsPersistAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Projects().Create(ctx, domain.Project{ID: "prj_1", Name: "A", Slug: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Projects().Create(ctx, domain.Project{ID: "prj_2", Name: "A2", Slug: "a"}); !errors.Is(err, gerr.ErrProjectExists) {
		t.Fatalf("duplicate slug: %v", err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s2.Projects().GetBySlug(ctx, "a")
	if err != nil || p.ID != "prj_1" {
		t.Fatalf("after reopen: %+v %v", p, err)
	}
	if _, err := s2.Projects().GetByID(ctx, "nope"); !errors.Is(err, gerr.ErrProjectNotFound) {
		t.Fatalf("not found: %v", err)
	}
}

func TestSnapshotVersionUniquePerProject(t *testing.T) {
	s, _ := Open(t.TempDir())
	ctx := context.Background()
	now := time.Now()
	mk := func(id, proj, ver string, at time.Time) domain.Snapshot {
		return domain.Snapshot{ID: id, ProjectID: proj, Version: ver, CreatedAt: at}
	}
	if err := s.Snapshots().Create(ctx, mk("s1", "p1", "1.0.0", now)); err != nil {
		t.Fatal(err)
	}
	if err := s.Snapshots().Create(ctx, mk("s2", "p1", "1.0.0", now)); !errors.Is(err, gerr.ErrVersionExists) {
		t.Fatalf("same version in same project: %v", err)
	}
	if err := s.Snapshots().Create(ctx, mk("s3", "p2", "1.0.0", now)); err != nil {
		t.Fatalf("same version in other project should work: %v", err)
	}
	s.Snapshots().Create(ctx, mk("s4", "p1", "1.0.1", now.Add(time.Minute)))
	list, _ := s.Snapshots().ListByProject(ctx, "p1")
	if len(list) != 2 || list[0].Version != "1.0.1" {
		t.Fatalf("expected newest first: %+v", list)
	}
}

func TestConcurrentSnapshotCreatesAreSafe(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := s.Snapshots().Create(ctx, domain.Snapshot{ID: fmt.Sprintf("s%d", i), ProjectID: "p", Version: fmt.Sprintf("v%d", i)})
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("file corrupted by concurrent writes: %v", err)
	}
	list, _ := s2.Snapshots().ListByProject(ctx, "p")
	if len(list) != 25 {
		t.Fatalf("lost writes: %d of 25", len(list))
	}
}

func TestMachineUpsertRefreshesInsteadOfDuplicating(t *testing.T) {
	s, _ := Open(t.TempDir())
	ctx := context.Background()
	m := domain.Machine{UserID: "u", Name: "laptop", Hostname: "h", GuardianVersion: "0.1.0"}
	a, _ := s.Machines().Upsert(ctx, m)
	m.GuardianVersion = "0.2.0"
	b, _ := s.Machines().Upsert(ctx, m)
	if a.ID == "" || a.ID != b.ID || b.GuardianVersion != "0.2.0" {
		t.Fatalf("upsert: %+v %+v", a, b)
	}
	list, _ := s.Machines().ListByUser(ctx, "u")
	if len(list) != 1 {
		t.Fatalf("duplicated: %d", len(list))
	}
}

func TestCorruptFileIsReportedNotSilentlyReset(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	s.Projects().Create(context.Background(), domain.Project{ID: "prj_1", Slug: "a"})
	if err := writeFile(dir+"/projects.json", "{not json"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); !errors.Is(err, gerr.ErrStorageUnavailable) {
		t.Fatalf("want storage error for corrupt file, got %v", err)
	}
}
