package flowexec

import (
	"context"
	"flow-batch-automator/desktop/internal/browser"
	"github.com/google/uuid"
	"strings"
	"time"
)

// CreateProjectOnHome creates a new Flow project from flow.google.com home and returns the project UUID.
func CreateProjectOnHome(ctx context.Context, sess *browser.PageSession, _ string) (string, error) {
	snap, err := browser.InspectSession(ctx, sess)
	if err != nil {
		return "", err
	}
	if snap.Busy || snap.State == "login-required" {
		return "", preflightError("O projeto está ocupado ou exige login.")
	}
	draft, e := browser.ComposerText(ctx, sess)
	if e != nil || strings.TrimSpace(draft) != "" {
		return "", preflightError("Preserve o texto do compositor antes de criar o projeto.")
	}
	if snap.ProjectID != "" {
		if err = sess.Navigate(ctx, browser.FlowHomeURL); err != nil {
			return "", err
		}
	}
	var point struct {
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
		Ready bool    `json:"ready"`
	}
	err = sess.Eval(ctx, prepareProjectJS, &point)
	if err != nil || !point.Ready {
		return "", NewExecutionError("project_creation_not_sent", "Controle Novo projeto indisponível ou ambíguo na página inicial.", true, false)
	}
	if err = sess.ClickPoint(ctx, point.X, point.Y); err != nil {
		return "", NewExecutionError("project_creation_unknown", "O clique de criação não foi confirmado. Confira o Flow antes de repetir.", false, false)
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		var curURL string
		if uErr := sess.Eval(ctx, "location.href", &curURL); uErr == nil {
			if pid := browser.ParseProjectID(curURL); pid != "" {
				if _, pErr := uuid.Parse(pid); pErr == nil {
					return pid, nil
				}
			}
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", NewExecutionError("project_creation_unknown", "Criação interrompida após envio. Confira no Flow.", false, false)
		case <-timer.C:
		}
	}
	return "", NewExecutionError("project_creation_unknown", "O projeto foi clicado, mas o UUID não apareceu na URL em 30s.", false, false)
}
