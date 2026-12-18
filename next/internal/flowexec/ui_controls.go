package flowexec

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"flow-batch-automator/desktop/internal/browser"
)

var creditQuotePattern = regexp.MustCompile(`^(\d[\d,]*)\s+credits?$`)

// ImageModelLabel maps stored order imageModel IDs to human-readable labels shown in Flow's UI.
var ImageModelLabel = map[string]string{
	"nano-banana-3":      "Nano Banana 3",
	"nano-banana-pro":    "Nano Banana Pro",
	"nano-banana-2":      "Nano Banana 2",
	"nano-banana-2-lite": "Nano Banana 2 Lite",
}

// VideoModelLabel maps stored order videoModel IDs to human-readable UI labels.
var VideoModelLabel = map[string]string{
	"veo-3.1-lite":    "Veo 3.1 Lite",
	"veo-3.1-fast":    "Veo 3.1 Fast",
	"veo-3.1-quality": "Veo 3.1 Quality",
	"omni-1.2-flash":  "Omni 1.2 Flash",
	"omni-1.1-flash":  "Omni 1.1 Flash",
}

func listProjectGridAssets(ctx context.Context, sess *browser.PageSession, projectID string, limit, maxScrolls int) (AssetListing, error) {
	if _, err := browser.RequireCurrentProject(ctx, sess, projectID); err != nil {
		return AssetListing{}, err
	}
	var out struct {
		Assets       []ProjectAsset `json:"assets"`
		Unidentified bool           `json:"unidentified"`
		ReachedEnd   bool           `json:"reachedEnd"`
	}
	err := sess.CallJS(ctx, `async (limit, maxScrolls) => {
		const scroller = document.querySelector(".page-container");
		const startTop = scroller ? scroller.scrollTop : 0;
		if (scroller) {
			scroller.scrollTop = 0;
			await new Promise(r => setTimeout(r, 200));
		}
		const found = new Map();
		let unidentified = false;
		let reachedEnd = false;
		const deadline = Date.now() + 12000;
		for (let step = 0; step <= maxScrolls && Date.now() < deadline; step++) {
			for (const tile of document.querySelectorAll("flow-grid-tile-container")) {
				if (tile.querySelector("flow-collection-tile, flow-error-tile, flow-scene-tile")) continue;
				const video = tile.querySelector("flow-video-tile");
				const image = tile.querySelector("flow-image-tile");
				if (!video && !image) continue;
				const id = tile.querySelector("[data-media-id]")?.getAttribute("data-media-id") || "";
				if (!/^[a-zA-Z0-9_-]{1,128}$/.test(id)) {
					unidentified = true;
					continue;
				}
				if (!found.has(id) && found.size < limit) {
					found.set(id, { mediaId: id, title: (tile.getAttribute("aria-label") || "").slice(0, 500), kind: video ? "video" : "image" });
				}
			}
			if (found.size >= limit || step === maxScrolls || !scroller) break;
			const prev = scroller.scrollTop;
			scroller.scrollTop = prev + Math.max(1, scroller.clientHeight * 0.8);
			await new Promise(r => setTimeout(r, 200));
			if (scroller.scrollTop === prev) {
				reachedEnd = true;
				break;
			}
		}
		if (scroller) scroller.scrollTop = startTop;
		return { assets: Array.from(found.values()), unidentified, reachedEnd };
	}`, []any{limit, maxScrolls}, &out)
	if err != nil {
		return AssetListing{}, err
	}
	return AssetListing{
		ProjectID:             projectID,
		Scope:                 "current-view",
		Assets:                out.Assets,
		ReachedEnd:            out.ReachedEnd,
		UnidentifiedTilesSeen: out.Unidentified,
	}, nil
}

// ConfirmLegacyGridImage verifies via DOM grid whether mediaID exists as a rendered flow-image-tile.
func ConfirmLegacyGridImage(ctx context.Context, sess *browser.PageSession, projectID, mediaID string, timeout time.Duration) (*RPCImage, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		listing, err := listProjectGridAssets(ctx, sess, projectID, 120, 8)
		if err != nil {
			return nil, err
		}
		for _, a := range listing.Assets {
			if a.MediaID == mediaID && a.Kind == "image" {
				return &RPCImage{MediaID: mediaID}, nil
			}
		}
		timer := time.NewTimer(1500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, NewExecutionError("image_confirm_timeout", "A imagem não foi confirmada na grade legada.", true, false)
}

// ConfirmImage waits up to timeout for mediaID to become selectable via RPC (or legacy grid fallback).
func ConfirmImage(ctx context.Context, sess *browser.PageSession, projectID, mediaID string, timeout time.Duration) (*RPCImage, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		img, err := ReadRPCImage(ctx, sess, projectID, mediaID)
		if err != nil {
			if ee, ok := AsExecutionError(err); ok && ee.Code == "flow_session_missing" {
				return ConfirmLegacyGridImage(ctx, sess, projectID, mediaID, time.Until(deadline))
			}
			return nil, err
		}
		if img != nil {
			return img, nil
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, NewExecutionError("image_confirm_timeout", fmt.Sprintf("A imagem %s não foi confirmada no projeto dentro de %s.", mediaID, timeout), true, false)
}

// ApplyGenerationSettings configures Flow's Settings popover and verifies exact credit cost.
func ApplyGenerationSettings(ctx context.Context, sess *browser.PageSession, mode, modelID, aspect string, maxCredits int) (int, error) {
	modelLabel, err := resolveModelLabel(ctx, sess, mode, modelID)
	if err != nil {
		return 0, err
	}
	var out struct {
		OK         bool   `json:"ok"`
		Code       string `json:"code"`
		Message    string `json:"message"`
		CreditText string `json:"creditText"`
	}
	err = sess.CallJS(ctx, applySettingsJS, []any{mode, modelLabel, aspect, modelID}, &out)
	if err != nil {
		return 0, NewExecutionError("flow_settings_failed", fmt.Sprintf("Falha ao aplicar configurações no Flow: %v", err), true, false)
	}
	if !out.OK {
		return 0, NewExecutionError(out.Code, out.Message, true, false)
	}
	matches := creditQuotePattern.FindStringSubmatch(strings.TrimSpace(strings.ToLower(out.CreditText)))
	if len(matches) != 2 {
		return 0, NewExecutionError("flow_credits_unknown", fmt.Sprintf("Cotação de créditos inválida (%q) nas configurações.", out.CreditText), true, false)
	}
	credits, err := strconv.Atoi(strings.ReplaceAll(matches[1], ",", ""))
	if err != nil {
		return 0, NewExecutionError("flow_credits_unknown", "Não foi possível ler o valor de créditos.", true, false)
	}
	if credits > maxCredits {
		return 0, NewExecutionError("flow_credits_exceeded", fmt.Sprintf("Custo da geração (%d créditos) excede o limite aprovado (%d).", credits, maxCredits), true, true)
	}
	return credits, nil
}

func resolveModelLabel(ctx context.Context, sess *browser.PageSession, mode, modelID string) (string, error) {
	catalogue, err := ReadModelCatalog(ctx, sess)
	if err != nil {
		return "", err
	}
	matches := []FlowModelFamily{}
	for _, family := range catalogue.Models {
		if family.Kind != mode || !family.Available {
			continue
		}
		for _, usage := range family.Usages {
			if usage.ID == modelID {
				matches = append(matches, family)
				break
			}
		}
	}
	if len(matches) == 0 {
		code := "flow_model_unavailable"
		if mode == "video" {
			code = "flow_video_model_unavailable"
		}
		return "", NewExecutionError(code, "O modelo registrado não está disponível no catálogo.", true, false)
	}
	if len(matches) != 1 {
		return "", preflightError("O modelo registrado não está disponível no catálogo.")
	}
	return matches[0].DisplayName, nil
}

// AttachImage opens the asset picker modal ('Add ingredients...' or 'Start') and attaches media.
func AttachImage(ctx context.Context, sess *browser.PageSession, media RPCImage, asStartFrame bool) error {
	imageURL := media.ImageURL
	var out struct {
		OK      bool   `json:"ok"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	err := sess.CallJS(ctx, attachImageJS, []any{media.MediaID, imageURL, asStartFrame}, &out)
	if err != nil {
		return NewExecutionError("flow_attach_failed", fmt.Sprintf("Falha ao anexar imagem %s: %v", media.MediaID, err), true, false)
	}
	if !out.OK {
		return NewExecutionError(out.Code, out.Message, true, false)
	}
	return nil
}

// ClickStartGeneration locates and clicks Google Flow's submit button.
func ClickStartGeneration(ctx context.Context, sess *browser.PageSession) error {
	var point struct {
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
		Found bool    `json:"found"`
	}
	err := sess.Eval(ctx, `(() => {
 const buttons=[...document.querySelectorAll('button,[role="button"]')].filter(el=>{
 const r=el.getBoundingClientRect();return r.width>0&&r.height>0&&!el.disabled&&(el.getAttribute('aria-label')||el.textContent||'').trim()==='Start generation';});
 if(buttons.length!==1)return {found:false};const button=buttons[0];button.scrollIntoView({block:'center'});const r=button.getBoundingClientRect();
 return {found:document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('button,[role="button"]')===button,x:r.x+r.width/2,y:r.y+r.height/2};
 })()`, &point)
	if err != nil {
		return err
	}
	if !point.Found {
		return preflightError("Botão Start generation indisponível ou ambíguo.")
	}
	return sess.ClickPoint(ctx, point.X, point.Y)
}
