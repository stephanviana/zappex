package flowexec

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"flow-batch-automator/desktop/internal/browser"
)

const batchExecutePath = "/_/AiSandboxAngularFrontend/data/batchexecute"

// RPCImage describes a confirmed Flow image asset.
type RPCImage struct {
	MediaID  string `json:"mediaId"`
	ImageURL string `json:"imageUrl,omitempty"`
}

// AssetListing describes assets inspected inside a Google Flow project.
type AssetListing struct {
	ProjectID             string         `json:"projectId"`
	Scope                 string         `json:"scope"`
	Assets                []ProjectAsset `json:"assets"`
	ReachedEnd            bool           `json:"reachedEnd"`
	UnidentifiedTilesSeen bool           `json:"unidentifiedTilesSeen"`
}

// ReadBrowserRPC executes a read-only batchexecute RPC inside the authenticated Google Flow page.
func ReadBrowserRPC(ctx context.Context, sess *browser.PageSession, req FlowRPCRequest) (FlowRPCValue, error) {
	if req.Payload == nil {
		req.Payload = []any{}
	}
	var reply struct {
		OK   bool   `json:"ok"`
		Body string `json:"body"`
		Code string `json:"code"`
		Sent bool   `json:"sent"`
	}
	if err := sess.CallJS(ctx, rpcInPageFunction, []any{req, int(ResponseTimeout / time.Millisecond)}, &reply); err != nil {
		return FlowRPCValue{}, NewExecutionError("flow_rpc_interrupted", fmt.Sprintf("A consulta ao Flow foi interrompida: %v", err), true, false)
	}
	if !reply.OK {
		return FlowRPCValue{}, NewExecutionError(reply.Code, "A consulta ao Flow não foi confirmada. Confira o projeto.", true, false)
	}
	payload, err := DecodeEnvelope(reply.Body, req.RPCID)
	if err != nil {
		return FlowRPCValue{}, err
	}
	return ReadFlowPayload(req, payload)
}

const rpcInPageFunction = `async (request, timeoutMs) => {
	const metadata = window.WIZ_global_data;
	const fail = (code, sent = false) => ({ ok: false, code, sent });
	const inProject = () =>
		location.origin === "https://flow.google.com" &&
		(request.rpcId === "HTrJv"
			? true
			: location.pathname.replace(/\/$/, "") === "/project/" + request.projectId);
	if (!inProject()) return fail("flow_project_changed");
	if (!["jwpduf", "Zzl0ze", "as29s", "HTrJv"].includes(request.rpcId)) return fail("flow_rpc_read_only");
	if (!metadata || typeof metadata.SNlM0e !== "string" || !metadata.SNlM0e) return fail("flow_session_missing");
	const query = new URLSearchParams({
		rpcids: request.rpcId,
		"source-path": location.pathname,
		bl: typeof metadata.cfb2h === "string" ? metadata.cfb2h : "",
		"f.sid": typeof metadata.FdrFJe === "string" ? metadata.FdrFJe : "",
		hl: (document.documentElement.lang || "en").split("-")[0],
		_reqid: String(Math.floor(Math.random() * 900000) + 100000),
		rt: "c",
	});
	const envelope = JSON.stringify([[[request.rpcId, JSON.stringify(request.payload || []), null, "generic"]]]);
	try {
		const response = await fetch("/_/AiSandboxAngularFrontend/data/batchexecute?" + query.toString(), {
			method: "POST",
			credentials: "include",
			redirect: "error",
			headers: {
				"content-type": "application/x-www-form-urlencoded;charset=UTF-8",
				"x-same-domain": "1",
			},
			body: new URLSearchParams({ "f.req": envelope, at: metadata.SNlM0e }),
			signal: AbortSignal.timeout(timeoutMs || 180000),
		});
		if (!response.ok) return fail("flow_http_error", true);
		const body = await response.text();
		if (!inProject()) return fail("flow_project_changed", true);
		if (body.length > 32000000) return fail("flow_response_large", true);
		if (body.includes(metadata.SNlM0e)) return fail("flow_response_sensitive", true);
		return { ok: true, body };
	} catch {
		return fail("flow_request_unknown", true);
	}
}`

// ObserveAction runs triggerFn while capturing CDP Network responses for req.RPCID.
func ObserveAction(ctx context.Context, sess *browser.PageSession, req FlowRPCRequest, triggerFn func() error) (FlowRPCValue, error) {
	events, cancel := sess.Subscribe("Network.", false)
	defer cancel()

	if err := triggerFn(); err != nil {
		return FlowRPCValue{}, err
	}

	deadline := time.Now().Add(ResponseTimeout)
	pending := make(map[string]int) // requestID -> HTTP status once matching responseReceived fires
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return FlowRPCValue{}, NewExecutionError("flow_response_unconfirmed", "A resposta não foi confirmada após a intenção de envio. Confira o projeto antes de repetir.", false, false)
		}
		timer := time.NewTimer(remaining)
		select {
		case ev := <-events:
			timer.Stop()
			switch ev.Method {
			case "Network.responseReceived":
				var msg struct {
					RequestID string `json:"requestId"`
					Response  struct {
						URL    string `json:"url"`
						Status int    `json:"status"`
					} `json:"response"`
				}
				if json.Unmarshal(ev.Params, &msg) == nil && responseMatchesRPC(msg.Response.URL, req.RPCID) {
					pending[msg.RequestID] = msg.Response.Status
				}
			case "Network.loadingFailed":
				var msg struct {
					RequestID string `json:"requestId"`
				}
				if json.Unmarshal(ev.Params, &msg) == nil && pending[msg.RequestID] > 0 {
					delete(pending, msg.RequestID)
					return FlowRPCValue{}, NewExecutionError("flow_http_error", "A resposta de rede do Flow falhou durante a leitura.", false, false)
				}
			case "Network.loadingFinished":
				var msg struct {
					RequestID string `json:"requestId"`
				}
				if json.Unmarshal(ev.Params, &msg) == nil {
					if status, ok := pending[msg.RequestID]; ok {
						delete(pending, msg.RequestID)
						if status < 200 || status >= 300 {
							return FlowRPCValue{}, NewExecutionError("flow_http_error", "O Flow não confirmou a operação. Confira o projeto antes de repetir.", false, false)
						}
						var bodyRes struct {
							Body          string `json:"body"`
							Base64Encoded bool   `json:"base64Encoded"`
						}
						if err := sess.Call(ctx, "Network.getResponseBody", map[string]any{"requestId": msg.RequestID}, &bodyRes); err != nil {
							return FlowRPCValue{}, NewExecutionError("flow_response_unconfirmed", fmt.Sprintf("Não foi possível ler o corpo da resposta RPC: %v", err), false, false)
						}
						text := bodyRes.Body
						if bodyRes.Base64Encoded {
							decoded, err := base64.StdEncoding.DecodeString(bodyRes.Body)
							if err != nil {
								return FlowRPCValue{}, NewExecutionError("flow_response_invalid", "Corpo base64 inválido na resposta RPC.", false, false)
							}
							text = string(decoded)
						}
						payload, err := DecodeEnvelope(text, req.RPCID)
						if err != nil {
							return FlowRPCValue{}, err
						}
						return ReadFlowPayload(req, payload)
					}
				}
			}
		case <-timer.C:
			return FlowRPCValue{}, NewExecutionError("flow_response_unconfirmed", "A resposta não foi confirmada após 180s. Confira o projeto antes de repetir.", false, false)
		case <-ctx.Done():
			timer.Stop()
			return FlowRPCValue{}, ctx.Err()
		}
	}
}

func responseMatchesRPC(rawURL, rpcID string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme+"://"+u.Host != browser.FlowOrigin || u.Path != batchExecutePath {
		return false
	}
	for _, id := range strings.Split(u.Query().Get("rpcids"), ",") {
		if id == rpcID {
			return true
		}
	}
	return false
}

// ReadModelCatalog fetches supported image and video model families from HTrJv.
func ReadModelCatalog(ctx context.Context, sess *browser.PageSession) (*FlowModelCatalog, error) {
	val, err := ReadBrowserRPC(ctx, sess, FlowRPCRequest{
		RPCID:   "HTrJv",
		Payload: []any{},
	})
	if err != nil {
		return nil, err
	}
	if val.ModelCatalog == nil {
		return nil, NewExecutionError("flow_models_invalid", "O catálogo de modelos do Flow retornou vazio.", true, false)
	}
	return val.ModelCatalog, nil
}

// ReadRPCImage locates an image asset in projectId via Zzl0ze and confirms availability via as29s.
func ReadRPCImage(ctx context.Context, sess *browser.PageSession, projectID, mediaID string) (*RPCImage, error) {
	found, err := ReadBrowserRPC(ctx, sess, FlowRPCRequest{
		RPCID:         "Zzl0ze",
		ProjectID:     projectID,
		MediaKind:     "image",
		SourceMediaID: mediaID,
		Payload:       []any{"projects/" + projectID, nil, nil, nil, []int{1}},
	})
	if err != nil {
		return nil, err
	}
	if found.SourceFound == nil || !*found.SourceFound || found.MediaID == nil || !strings.EqualFold(*found.MediaID, mediaID) || found.OperationID == "" {
		return nil, nil
	}
	return ReadListedImage(ctx, sess, projectID, mediaID, found.OperationID, found.ImageURL)
}

// ReadListedImage confirms an asset already identified in Zzl0ze via as29s.
func ReadListedImage(ctx context.Context, sess *browser.PageSession, projectID, mediaID, operationID, thumbnail string) (*RPCImage, error) {
	img, err := ReadBrowserRPC(ctx, sess, FlowRPCRequest{
		RPCID:       "as29s",
		ProjectID:   projectID,
		MediaID:     mediaID,
		OperationID: operationID,
		MediaKind:   "image",
		Payload:     []any{mediaID},
	})
	if err != nil {
		return nil, err
	}
	imgURL := thumbnail
	if imgURL == "" {
		imgURL = img.ImageURL
	}
	if img.ImageAvailable == nil || !*img.ImageAvailable || img.MediaID == nil || !strings.EqualFold(*img.MediaID, mediaID) {
		return nil, nil
	}
	return &RPCImage{MediaID: mediaID, ImageURL: imgURL}, nil
}

// QueryRPCVideo performs a single read-only poll for video completion via jwpduf/Zzl0ze/as29s.
func QueryRPCVideo(ctx context.Context, sess *browser.PageSession, projectID, operationID string) (mediaID, videoURL string, ready bool, err error) {
	op, oErr := optionalVideoRPC(ctx, sess, FlowRPCRequest{
		RPCID:       "jwpduf",
		ProjectID:   projectID,
		OperationID: operationID,
		MediaKind:   "video",
		Payload:     []any{nil, nil, [][]string{{operationID}}},
	})
	if oErr != nil {
		return "", "", false, oErr
	}
	if op != nil {
		if m, u, ok, err := readyVideoResult(*op); err != nil || ok {
			return m, u, ok, err
		}
	}
	listing, lErr := ReadBrowserRPC(ctx, sess, FlowRPCRequest{
		RPCID:       "Zzl0ze",
		ProjectID:   projectID,
		OperationID: operationID,
		MediaKind:   "video",
		Payload:     []any{"projects/" + projectID, nil, nil, nil, []int{1}},
	})
	if lErr != nil {
		return "", "", false, lErr
	}
	if m, u, ok, err := readyVideoResult(listing); err != nil || ok {
		return m, u, ok, err
	}
	knownID := ""
	if listing.MediaID != nil {
		knownID = *listing.MediaID
	} else if op != nil && op.MediaID != nil {
		knownID = *op.MediaID
	}
	if knownID == "" {
		return "", "", false, nil
	}
	media, mErr := optionalVideoRPC(ctx, sess, FlowRPCRequest{
		RPCID:       "as29s",
		ProjectID:   projectID,
		OperationID: operationID,
		MediaID:     knownID,
		MediaKind:   "video",
		Payload:     []any{knownID},
	})
	if mErr != nil || media == nil {
		return "", "", false, mErr
	}
	return readyVideoResult(*media)
}

func optionalVideoRPC(ctx context.Context, sess *browser.PageSession, req FlowRPCRequest) (*FlowRPCValue, error) {
	val, err := ReadBrowserRPC(ctx, sess, req)
	if err != nil {
		if ee, ok := AsExecutionError(err); ok && ee.Code == "flow_response_invalid" {
			return nil, nil
		}
		return nil, err
	}
	return &val, nil
}

func readyVideoResult(val FlowRPCValue) (mediaID, videoURL string, ready bool, err error) {
	if val.OutcomeCode != nil && *val.OutcomeCode == 4 && val.Complaint == "unsafe_generation" {
		return "", "", false, NewExecutionError("flow_unsafe_generation", "O Flow recusou o conteúdo do take. Solicite revisão no chat.", false, true)
	}
	if val.MediaID != nil && *val.MediaID != "" && val.VideoURL != "" {
		return *val.MediaID, val.VideoURL, true, nil
	}
	return "", "", false, nil
}

// WaitForRPCVideo polls Flow until operationID completes with a CDN video URL or 15 minutes expire.
func WaitForRPCVideo(ctx context.Context, sess *browser.PageSession, projectID, operationID string) (mediaID, videoURL string, err error) {
	deadline := time.Now().Add(VideoTimeout)
	for time.Now().Before(deadline) {
		m, u, ok, qErr := QueryRPCVideo(ctx, sess, projectID, operationID)
		if qErr != nil {
			return "", "", qErr
		}
		if ok {
			return m, u, nil
		}
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", "", NewExecutionError("flow_video_timeout", "O vídeo enviado não foi confirmado. Confira o resultado no Flow antes de repetir.", false, false)
}

// InspectAssets lists assets in projectId via RPC ("project" scope) or DOM scrolling ("current-view").
func InspectAssets(ctx context.Context, sess *browser.PageSession, projectID, scope, imageID string, limit, maxScrolls int) (AssetListing, error) {
	if limit <= 0 {
		limit = 60
	}
	if maxScrolls <= 0 {
		maxScrolls = 25
	}
	if scope == "current-view" {
		return listProjectGridAssets(ctx, sess, projectID, limit, maxScrolls)
	}
	if _, err := browser.RequireCurrentProject(ctx, sess, projectID); err != nil {
		return AssetListing{}, err
	}
	rpcVal, err := ReadBrowserRPC(ctx, sess, FlowRPCRequest{
		RPCID:     "Zzl0ze",
		ProjectID: projectID,
		MediaKind: "assets",
		Payload:   []any{"projects/" + projectID, nil, nil, nil, []int{1}},
	})
	if err != nil {
		if ee, ok := AsExecutionError(err); ok && ee.Code == "flow_session_missing" && scope == "" {
			return listProjectGridAssets(ctx, sess, projectID, limit, maxScrolls)
		}
		return AssetListing{}, err
	}
	if rpcVal.ProjectAssets == nil {
		return AssetListing{}, NewExecutionError("flow_listing_invalid", "O Flow não confirmou a listagem do projeto.", true, false)
	}
	assets := rpcVal.ProjectAssets.Assets
	if imageID != "" {
		var matched []ProjectAsset
		for _, a := range assets {
			if a.Kind == "image" && a.MediaID == imageID {
				img, lErr := ReadListedImage(ctx, sess, projectID, imageID, a.OperationID, "")
				if lErr != nil {
					return AssetListing{}, lErr
				}
				if lErr == nil && img != nil {
					matched = []ProjectAsset{a}
				}
				break
			}
		}
		assets = matched
	}
	if len(assets) > limit {
		assets = assets[:limit]
	}
	clean := make([]ProjectAsset, 0, len(assets))
	for _, a := range assets {
		clean = append(clean, ProjectAsset{MediaID: a.MediaID, Title: a.Title, Kind: a.Kind})
	}
	return AssetListing{
		ProjectID:             projectID,
		Scope:                 "project",
		Assets:                clean,
		ReachedEnd:            false,
		UnidentifiedTilesSeen: rpcVal.ProjectAssets.Skipped,
	}, nil
}

// FindExistingImage locates mediaId specifically as a confirmed image asset.
func FindExistingImage(listing AssetListing, mediaID string) (ProjectAsset, error) {
	for _, a := range listing.Assets {
		if a.MediaID == mediaID {
			if a.Kind != "image" {
				break
			}
			return a, nil
		}
	}
	return ProjectAsset{}, browser.Errorf("image_not_found_in_view", "A imagem não foi confirmada por ID na visualização consultada. Confira filtros e limites da consulta; nenhuma imagem será gerada como fallback.")
}
