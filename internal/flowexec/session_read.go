package flowexec

import (
	"context"

	"zappex/internal/browser"
)

// ReadSession inspects an existing browser without taking UI operation locks,
// launching Chrome, selecting a project, or changing the queue.
func (r *Runtime) ReadSession(ctx context.Context) (browser.SessionSnapshot, error) {
	cfg, err := r.config()
	if err != nil {
		return browser.SessionSnapshot{}, err
	}
	if open, _ := browser.IsManualLoginOpen(cfg.Home); open {
		return browser.SessionSnapshot{State: "manual-login"}, nil
	}
	if _, err := browser.ReadProfileEndpoint(cfg.Profile); err != nil {
		return browser.SessionSnapshot{State: "browser-closed"}, nil
	}
	client, _, err := browser.ConnectExisting(ctx, cfg)
	if browser.IsCode(err, "browser_disconnected") {
		return browser.SessionSnapshot{State: "browser-closed"}, nil
	}
	if err != nil {
		return browser.SessionSnapshot{}, err
	}
	defer client.Close()
	page, _, err := client.SelectOrOpenFlowPage(ctx, "")
	if err != nil {
		return browser.SessionSnapshot{}, err
	}
	return browser.InspectSession(ctx, page)
}
