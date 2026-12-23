package browser

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// PromptSettleTimeout caps how long ExactPrompt waits for the composer text to settle.
const PromptSettleTimeout = 10 * time.Second

// SessionDiagnostics captures raw DOM probes used to determine session readiness.
type SessionDiagnostics struct {
	ComposerFound  bool   `json:"composerFound"`
	HasSignIn      bool   `json:"hasSignIn"`
	HasGrid        bool   `json:"hasGrid"`
	VisiblePctBusy bool   `json:"visiblePctBusy"`
	ProgressBusy   bool   `json:"progressBusy"`
	BusyText       string `json:"busyText,omitempty"`
}

// SessionSnapshot summarizes the current Google Flow tab state.
type SessionSnapshot struct {
	State       string             `json:"state"`
	URL         string             `json:"url"`
	ProjectID   string             `json:"projectId,omitempty"`
	TileCount   int                `json:"tileCount"`
	Busy        bool               `json:"busy"`
	Diagnostics SessionDiagnostics `json:"diagnostics"`
}

type rawDOMSession struct {
	URL            string `json:"url"`
	HasComposer    bool   `json:"hasComposer"`
	HasSignIn      bool   `json:"hasSignIn"`
	HasGrid        bool   `json:"hasGrid"`
	TileCount      int    `json:"tileCount"`
	ProgressBusy   bool   `json:"progressBusy"`
	VisiblePctBusy bool   `json:"visiblePctBusy"`
	BusyText       string `json:"busyText"`
}

var (
	whitespaceRunPattern = regexp.MustCompile(`\s+`)
	projectPathPattern   = regexp.MustCompile(`^/project/([^/?#]+)`)
)

// ParseProjectID extracts the Google Flow project ID from https://flow.google.com/project/<id>.
func ParseProjectID(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme+"://"+u.Host != FlowOrigin {
		return ""
	}
	m := projectPathPattern.FindStringSubmatch(u.Path)
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

// InspectSession probes URL and DOM elements to classify ready, login-required, or unknown session state.
func InspectSession(ctx context.Context, sess *PageSession) (SessionSnapshot, error) {
	var raw rawDOMSession
	err := sess.Eval(ctx, `(() => {
		const composer = document.querySelector('textarea:not([readonly]):not([disabled]), [contenteditable="true"], [contenteditable="plaintext-only"]');
		const signIn = Array.from(document.querySelectorAll('a,button')).some(el => {
			const rect = el.getBoundingClientRect();
			if (rect.width <= 0 || rect.height <= 0) return false;
			const text = (el.textContent || "").trim();
			return /^(Entrar|Sign in|Get started|Create with Flow)$/i.test(text);
		});
		const tiles = document.querySelectorAll('flow-grid-tile-container');
		const grid = Boolean(document.querySelector('flow-grid, flow-grid-tile-container, .page-container'));
		const progressEl = document.querySelector('flow-grid-tile-container [role="progressbar"], flow-progress-indicator, flow-progress-tile');
		let pctBusy = false;
		let busyText = "";
		for (const el of document.querySelectorAll('flow-grid-tile-container, flow-progress-indicator, flow-progress-tile')) {
			const txt = (el.textContent || "").trim();
			if (/\b\d{1,3}%/.test(txt)) {
				pctBusy = true;
				busyText = txt.slice(0, 120);
				break;
			}
		}
		if (!busyText && progressEl) {
			busyText = (progressEl.textContent || "busy").trim().slice(0, 120);
		}
		return {
			url: location.href,
			hasComposer: Boolean(composer && composer.getBoundingClientRect().width > 0),
			hasSignIn: signIn,
			hasGrid: grid,
			tileCount: tiles.length,
			progressBusy: Boolean(progressEl),
			visiblePctBusy: pctBusy,
			busyText
		};
	})()`, &raw)
	if err != nil {
		return SessionSnapshot{}, err
	}

	u, _ := url.Parse(raw.URL)
	state := "unknown"
	switch {
	case strings.HasPrefix(raw.URL, AccountsOrigin):
		state = "login-required"
	case u != nil && u.Scheme+"://"+u.Host == FlowOrigin:
		if strings.HasPrefix(u.Path, "/about") || (!raw.HasComposer && raw.HasSignIn) {
			state = "login-required"
		} else if raw.HasComposer {
			state = "ready"
		}
	}

	return SessionSnapshot{
		State:     state,
		URL:       raw.URL,
		ProjectID: ParseProjectID(raw.URL),
		TileCount: raw.TileCount,
		Busy:      raw.ProgressBusy || raw.VisiblePctBusy,
		Diagnostics: SessionDiagnostics{
			ComposerFound:  raw.HasComposer,
			HasSignIn:      raw.HasSignIn,
			HasGrid:        raw.HasGrid,
			VisiblePctBusy: raw.VisiblePctBusy,
			ProgressBusy:   raw.ProgressBusy,
			BusyText:       raw.BusyText,
		},
	}, nil
}

// OpenExistingProject reuses the open project tab or navigates to projectID if composer is empty.
func OpenExistingProject(ctx context.Context, sess *PageSession, projectID string) (SessionSnapshot, error) {
	if strings.TrimSpace(projectID) == "" {
		return SessionSnapshot{}, Errorf("missing_project_id", "projectId é obrigatório para abrir o projeto.")
	}
	snap, err := InspectSession(ctx, sess)
	if err != nil {
		return SessionSnapshot{}, err
	}
	if snap.Busy {
		return snap, Errorf("browser_busy", "Há geração em andamento no projeto.")
	}
	if snap.ProjectID == projectID {
		return snap, nil
	}
	if snap.State == "login-required" {
		return snap, Errorf("login_required", "Faça login no Google Flow usando flashflow_browser_login antes de abrir o projeto.")
	}
	draft, _ := ComposerText(ctx, sess)
	if strings.TrimSpace(draft) != "" {
		return snap, Errorf("composer_not_empty", "Existe texto não enviado na caixa de prompt atual; limpe-o ou conclua a etapa antes de trocar de projeto.")
	}
	targetURL := FlowOrigin + "/project/" + url.PathEscape(projectID) + "?hl=en"
	if err := sess.Navigate(ctx, targetURL); err != nil {
		return SessionSnapshot{}, err
	}
	return WaitForReadyComposer(ctx, sess, 15*time.Second)
}

// WaitForReadyComposer polls InspectSession until composer is ready or login/timeout triggers.
func WaitForReadyComposer(ctx context.Context, sess *PageSession, timeout time.Duration) (SessionSnapshot, error) {
	deadline := time.Now().Add(timeout)
	var last SessionSnapshot
	for {
		snap, err := InspectSession(ctx, sess)
		if err != nil {
			return SessionSnapshot{}, err
		}
		last = snap
		if snap.State == "login-required" {
			return snap, Errorf("login_required", "Sessão do Google Flow requer login manual.")
		}
		if snap.State == "ready" {
			return snap, nil
		}
		if time.Now().After(deadline) {
			return last, Errorf("session_not_ready", "A página do Flow (%s) não exibiu o composer em %s.", snap.URL, timeout)
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return SessionSnapshot{}, ctx.Err()
		case <-timer.C:
		}
	}
}

// RequireCurrentProject validates a read without navigating away from the current page.
func RequireCurrentProject(ctx context.Context, sess *PageSession, projectID string) (SessionSnapshot, error) {
	snapshot, err := InspectSession(ctx, sess)
	if err != nil {
		return snapshot, err
	}
	if snapshot.State != "ready" || snapshot.ProjectID != projectID {
		return snapshot, Errorf("wrong_page", "Abra o projeto solicitado antes da consulta.")
	}
	if snapshot.Busy {
		return snapshot, Errorf("session_busy", "Há uma geração em andamento no projeto.")
	}
	return snapshot, nil
}

// RequireIdleProject enforces that projectID is open, authenticated, and free of concurrent generation.
func RequireIdleProject(ctx context.Context, sess *PageSession, projectID string) (SessionSnapshot, error) {
	snap, err := OpenExistingProject(ctx, sess, projectID)
	if err != nil {
		return snap, err
	}
	if snap.State == "login-required" {
		return snap, Errorf("login_required", "Faça login no Google Flow usando flashflow_browser_login.")
	}
	if snap.State != "ready" {
		return snap, Errorf("wrong_page", "A aba selecionada (%s) não está pronta no projeto %s.", snap.URL, projectID)
	}
	if snap.Busy {
		return snap, Errorf("session_busy", "O projeto atual está ocupado com geração ou progresso em andamento (%s).", snap.Diagnostics.BusyText)
	}
	return snap, nil
}

// NormalizePromptText collapses line breaks and repeated whitespace to match Flow composer comparisons.
func NormalizePromptText(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	return whitespaceRunPattern.ReplaceAllString(trimmed, " ")
}

// ComposerText extracts the current text from the Google Flow ProseMirror or textarea composer.
func ComposerText(ctx context.Context, sess *PageSession) (string, error) {
	var raw string
	err := sess.Eval(ctx, `(() => {
		const el = document.querySelector('textarea:not([readonly]):not([disabled]), [contenteditable="true"], [contenteditable="plaintext-only"]');
		if (!el) return "";
		if (el.tagName === "TEXTAREA" || el.tagName === "INPUT") return el.value || "";
		const blocks = Array.from(el.querySelectorAll('p, div, h1, h2, h3, h4, h5, h6, li, blockquote'))
			.filter(node => !node.classList.contains('ProseMirror-trailingBreak'));
		if (blocks.length > 0) {
			return blocks.map(b => (b.innerText || b.textContent || "").replace(/\u200B/g, "")).join(" ");
		}
		return (el.innerText || el.textContent || "").replace(/\u200B/g, "");
	})()`, &raw)
	return NormalizePromptText(raw), err
}

// SetExactPrompt clears the composer, types/inserts target, and verifies the settled text matches within 10s.
func SetExactPrompt(ctx context.Context, sess *PageSession, target string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = PromptSettleTimeout
	}
	expected := NormalizePromptText(target)
	if expected == "" {
		return Errorf("empty_prompt", "O prompt de geração não pode ficar vazio.")
	}

	var focused bool
	err := sess.Eval(ctx, `(() => {
		const el = document.querySelector('textarea:not([readonly]):not([disabled]), [contenteditable="true"], [contenteditable="plaintext-only"]');
		if (!el) return false;
		el.focus();
		if (el.tagName === "TEXTAREA" || el.tagName === "INPUT") {
			el.select();
			el.value = "";
			el.dispatchEvent(new Event("input", { bubbles: true }));
			return true;
		}
		const sel = window.getSelection();
		const range = document.createRange();
		range.selectNodeContents(el);
		sel.removeAllRanges();
		sel.addRange(range);
		document.execCommand("delete", false);
		return true;
	})()`, &focused)
	if err != nil {
		return err
	}
	if !focused {
		return Errorf("composer_missing", "Caixa de prompt do Google Flow não encontrada.")
	}

	if err := sess.InsertText(ctx, target); err != nil {
		return err
	}

	deadline := time.Now().Add(timeout)
	var actual string
	for time.Now().Before(deadline) {
		var cErr error
		actual, cErr = ComposerText(ctx, sess)
		if cErr != nil {
			return cErr
		}
		if actual == expected {
			return nil
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return Errorf("prompt_mismatch", "O texto na caixa de prompt divergiu após 10s (esperado %d chars, obtido %d chars).", len(expected), len(actual))
}
