package desktop

import (
	"context"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/flowexec"
)

type BrowserOverview struct {
	Session browser.SessionSnapshot `json:"session"`
	Worker  flowexec.WorkerStatus   `json:"worker"`
}

func (s *Service) BrowserStatus() (BrowserOverview, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := s.flow.Status(ctx)
	return BrowserOverview{Session: session, Worker: s.flow.WorkerStatus()}, err
}
func (s *Service) BrowserLogin() (browser.ManualLoginResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s.flow.Login(ctx)
}
func (s *Service) BrowserConnect() (BrowserOverview, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	session, err := s.flow.Connect(ctx)
	if err != nil {
		return BrowserOverview{}, err
	}
	worker, err := s.flow.Start(ctx)
	return BrowserOverview{Session: session, Worker: worker}, err
}
func (s *Service) BrowserPair() (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.flow.Pair(ctx)
}
