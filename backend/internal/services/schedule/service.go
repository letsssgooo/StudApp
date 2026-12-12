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
	materials, err := visible(ctx, s.materials, a, id)
	if err != nil {
		return m.Detail{}, err
	}
	assignments, err := visible(ctx, s.assignments, a, id)
	return m.Detail{Lesson: lesson, Materials: materials, Assignments: assignments}, err
}
