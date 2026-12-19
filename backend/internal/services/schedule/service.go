package schedule

import (
	"context"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
	repo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/schedule"
)

// Источник возвращает опубликованные записи занятия, доступные этому пользователю.
type RelatedReader interface {
	VisibleForLesson(context.Context, m.Actor, int64) ([]m.Ref, error)
}

type Service struct {
	*repo.Repository
	materials, assignments RelatedReader
}

func New(store *repo.Repository, materials, assignments RelatedReader) *Service {
	return &Service{store, materials, assignments}
}

func visible(ctx context.Context, source RelatedReader, a m.Actor, id int64) ([]m.Ref, error) {
	if source != nil {
		refs, err := source.VisibleForLesson(ctx, a, id)
		if refs != nil || err != nil {
			return refs, err
		}
	}
	return []m.Ref{}, nil
}

func (s *Service) Detail(ctx context.Context, a m.Actor, id int64) (m.Detail, error) {
	lesson, err := s.One(ctx, a, id)
	if err != nil {
		return m.Detail{}, err
	}
	materials, err := s.Materials(ctx, a, id)
	if err != nil {
		return m.Detail{}, err
	}
	assignments, err := s.Assignments(ctx, a, id)
	return m.Detail{Lesson: lesson, Materials: materials, Assignments: assignments}, err
}

func (s *Service) Materials(ctx context.Context, a m.Actor, id int64) ([]m.Material, error) {
	items, err := s.Repository.Materials(ctx, a, id)
	if err != nil {
		return nil, err
	}
	refs, err := visible(ctx, s.materials, a, id)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		items = append(items, m.Material{ID: ref.ID, Title: ref.Name})
	}
	return items, nil
}

func (s *Service) Assignments(ctx context.Context, a m.Actor, id int64) ([]m.Assignment, error) {
	items, err := s.Repository.Assignments(ctx, a, id)
	if err != nil {
		return nil, err
	}
	refs, err := visible(ctx, s.assignments, a, id)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		items = append(items, m.Assignment{ID: ref.ID, Title: ref.Name})
	}
	return items, nil
}

func (s *Service) SaveMaterial(ctx context.Context, a m.Actor, lessonID, id int64, input m.ResourceInput) (m.Material, error) {
	return s.Repository.SaveMaterial(ctx, a, lessonID, id, input)
}

func (s *Service) SaveAssignment(ctx context.Context, a m.Actor, lessonID, id int64, input m.ResourceInput) (m.Assignment, error) {
	return s.Repository.SaveAssignment(ctx, a, lessonID, id, input)
}

func (s *Service) DeleteResource(ctx context.Context, a m.Actor, lessonID, id int64, kind string) error {
	return s.Repository.DeleteResource(ctx, a, lessonID, id, kind)
}
