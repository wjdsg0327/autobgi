package SessionActions

import (
	"context"
	"errors"
	"time"
)

type Service struct {
	Store           *Store
	Coordinator     *Coordinator
	Feature         FeatureConfig
	OperatorLimiter *RateLimiter
	IPLimiter       *RateLimiter
	RuntimeError    error
	cancel          context.CancelFunc
}

func NewService(store *Store, coordinator *Coordinator, feature FeatureConfig) *Service {
	return &Service{Store: store, Coordinator: coordinator, Feature: feature,
		OperatorLimiter: NewRateLimiter(5, time.Minute), IPLimiter: NewRateLimiter(5, time.Minute)}
}

func (s *Service) Initialize(parent context.Context) error {
	if s == nil || s.Store == nil || s.Coordinator == nil {
		return errors.New("session action service dependencies are incomplete")
	}
	if err := s.Store.Migrate(); err != nil {
		return err
	}
	if err := s.Store.RecoverInterrupted(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	if s.RuntimeError == nil {
		go s.cleanupLoop(ctx)
	}
	return nil
}

func (s *Service) Close() {
	if s != nil && s.cancel != nil {
		s.cancel()
	}
	if s != nil && s.Coordinator != nil {
		s.Coordinator.closeBoundRuns()
		if closer, ok := s.Coordinator.scheduler.(interface{ Close() error }); ok {
			_ = closer.Close()
		}
	}
}

func (s *Service) cleanupLoop(ctx context.Context) {
	_, _ = s.Coordinator.scheduler.CleanupStale(ctx, time.Now().Add(-24*time.Hour))
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			_, _ = s.Coordinator.scheduler.CleanupStale(ctx, now.Add(-24*time.Hour))
		}
	}
}
