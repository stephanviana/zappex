package flowexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"zappex/internal/browser"
	"zappex/internal/flowtiming"
	"zappex/internal/queue"
)

type TakeEmitter func(any) error

type takeRun struct {
	command    queue.FlowExecuteMessage
	page       *browser.PageSession
	cfg        browser.Config
	emit       TakeEmitter
	imageSent  bool
	videoSent  bool
	videoPhase bool
}

func ExecuteTake(ctx context.Context, cfg browser.Config, command queue.FlowExecuteMessage, emit TakeEmitter) {
	run := &takeRun{command: command, cfg: cfg, emit: emit}
	err := run.execute(ctx)
	if err == nil {
		return
	}
	currentSent := run.imageSent
	if run.videoPhase {
		currentSent = run.videoSent
	}
	state := "uncertain"
	known, ok := AsExecutionError(err)
	if !currentSent && (ok && known.NotSubmitted) || ok && known.ConfirmedFailure {
		state = "failed"
	}
	code, message := "flow_execution_interrupted", "A tentativa não foi confirmada. Confira o Flow antes de repetir."
	if ok {
		code, message = known.Code, known.Message
	}
	_ = run.progress(state, nil, &queue.QueueError{Code: code, Message: message, NotSubmitted: state == "failed" && !run.imageSent && !run.videoSent})
}

func (t *takeRun) progress(state string, result *queue.QueueResult, failure *queue.QueueError) error {
	return t.emit(queue.QueueProgressMessage{Type: "queue-progress", TaskID: t.command.TaskID, AttemptID: t.command.AttemptID, State: state, GenerationID: "zappex-" + t.command.AttemptID, Result: result, Error: failure})
}
func (t *takeRun) checkpoint(stage, media, operation, source, download string) error {
	checkpoint := queue.QueueCheckpointMessage{Type: "queue-checkpoint", TaskID: t.command.TaskID, AttemptID: t.command.AttemptID, Stage: stage, MediaID: media, OperationID: operation, SourceTaskID: source}
	if download != "" {
		checkpoint.DownloadID = download
	}
	return t.emit(checkpoint)
}

func (t *takeRun) execute(ctx context.Context) error {
	if err := validateCommand(t.command); err != nil {
		return err
	}
	release, err := browser.ReserveBrowser(t.cfg.Home)
	if err != nil {
		return preflightError("O navegador está reservado.")
	}
	defer release()
	if err = NewAttemptReceipts(t.cfg.Home).Record(t.command.AttemptID); err != nil {
		return err
	}
	client, _, err := browser.ConnectExisting(ctx, t.cfg)
	if err != nil {
		return preflightError("Conecte o Chrome dedicado.")
	}
	defer client.Close()
	t.page, _, err = client.SelectOrOpenFlowPage(ctx, "")
	if err != nil {
		return preflightError("Confira a aba do Flow.")
	}
	if err = t.page.EnsureBrowserRendering(ctx); err != nil {
		return preflightError("Restaure a janela do Chrome.")
	}
	if _, err = browser.OpenExistingProject(ctx, t.page, t.command.Flow.ProjectID); err != nil {
		return preflightError("O projeto não está disponível.")
	}
	if t.command.AttemptNumber > 1 {
		if err = t.page.Navigate(ctx, browser.FlowOrigin+"/project/"+t.command.Flow.ProjectID+"?hl=en"); err != nil {
			return err
		}
	}
	if _, err = browser.RequireIdleProject(ctx, t.page, t.command.Flow.ProjectID); err != nil {
		return preflightError("O projeto está ocupado.")
	}
	draft, err := browser.ComposerText(ctx, t.page)
	if err != nil || strings.TrimSpace(draft) != "" {
		return preflightError("Preserve o texto existente no compositor.")
	}
	// Detect a withdrawn model before upload or any generation checkpoint.
	if t.command.SourceImage == nil {
		if _, err := resolveModelLabel(ctx, t.page, "image", t.command.Flow.ImageModel); err != nil {
			return err
		}
	}
	if _, err := resolveModelLabel(ctx, t.page, "video", t.command.Flow.VideoModel); err != nil {
		return err
	}
	frame, err := t.prepareFrame(ctx)
	if err != nil {
		return err
	}
	t.videoPhase = true
	if err = delayContext(ctx, flowtiming.BeforeVideo()); err != nil {
		return err
	}
	return t.generateVideo(ctx, *frame)
}

func validateCommand(c queue.FlowExecuteMessage) error {
	for _, id := range []string{c.TaskID, c.AttemptID, c.Flow.ProjectID} {
		if _, err := uuid.Parse(id); err != nil {
			return preflightError("Identidade de take inválida.")
		}
	}
	images := 1
	if c.SourceImage != nil {
		if _, err := uuid.Parse(c.SourceImage.TaskID); err != nil {
			return preflightError("Take de origem inválido.")
		}
		images = 0
	}
	if c.Type != "flow-execute" || c.Flow.Driver != "browser-ui" || c.Flow.Seed != nil || c.Flow.Approval.ApprovedAt <= 0 || c.Flow.Approval.ImageGenerations != images || c.Flow.Approval.VideoGenerations != 1 || c.Flow.Output == nil || c.Flow.MaxVideoCredits <= 0 || c.Flow.MaxVideoCredits > 25 {
		return preflightError("Autorização ou parâmetros incompatíveis.")
	}
	if c.SourceImage != nil {
		if _, ok := ValidID(c.SourceImage.MediaID); !ok {
			return preflightError("Imagem de origem inválida.")
		}
	}
	return nil
}

func (t *takeRun) prepareFrame(ctx context.Context) (*RPCImage, error) {
	c := t.command
	if c.SourceImage != nil {
		image, err := ConfirmImage(ctx, t.page, c.Flow.ProjectID, c.SourceImage.MediaID, ImageReuseTimeout)
		if err != nil {
			return nil, err
		}
		if err = t.progress("submitted", nil, nil); err != nil {
			return nil, err
		}
		if err = t.progress("generating", nil, nil); err != nil {
			return nil, err
		}
		return image, t.checkpoint("image_reused", image.MediaID, "", c.SourceImage.TaskID, "")
	}
	reference, err := t.uploadReference(ctx)
	if err != nil {
		return nil, err
	}
	if err = t.progress("submitted", nil, nil); err != nil {
		return nil, err
	}
	if err = t.checkpoint("reference_uploaded", reference, "", "", ""); err != nil {
		return nil, err
	}
	if err = t.progress("generating", nil, nil); err != nil {
		return nil, err
	}
	image, err := ConfirmImage(ctx, t.page, c.Flow.ProjectID, reference, ImageConfirmTimeout)
	if err != nil {
		return nil, err
	}
	if err = AttachImage(ctx, t.page, *image, false); err != nil {
		return nil, err
	}
	if err = delayContext(ctx, flowtiming.BeforeImage()); err != nil {
		return nil, err
	}
	prompt := c.Original.ImagePrompt
	var parsed struct {
		Prompt string `json:"prompt"`
	}
	if json.Unmarshal([]byte(prompt), &parsed) == nil && strings.TrimSpace(parsed.Prompt) != "" {
		prompt = parsed.Prompt
	}
	if err = browser.SetExactPrompt(ctx, t.page, prompt, 10*time.Second); err != nil {
		return nil, err
	}
	accepted, err := ObserveAction(ctx, t.page, FlowRPCRequest{RPCID: "ogiZ0b", ProjectID: c.Flow.ProjectID}, func() error { t.imageSent = true; return ClickStartGeneration(ctx, t.page) })
	if err != nil {
		return nil, err
	}
	if accepted.MediaID == nil {
		return nil, NewExecutionError("flow_image_unconfirmed", "O Flow não confirmou o ID da imagem.", false, false)
	}
	image, err = ConfirmImage(ctx, t.page, c.Flow.ProjectID, *accepted.MediaID, ImageConfirmTimeout)
	if err != nil {
		return nil, err
	}
	return image, t.checkpoint("image_generated", image.MediaID, "", "", "")
}

func (t *takeRun) uploadReference(ctx context.Context) (string, error) {
	c := t.command
	path, err := NewAttemptReceipts(t.cfg.Home).ReferencePath(c.Flow.Reference.AssetID)
	if err != nil {
		return "", preflightError("Material local ausente.")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", preflightError("Material local indisponível.")
	}
	digest := sha256.Sum256(raw)
	if int64(len(raw)) != c.Flow.Reference.Bytes || hex.EncodeToString(digest[:]) != c.Flow.Reference.SHA256 {
		return "", preflightError("O material difere da referência autorizada.")
	}
	if _, err = ApplyGenerationSettings(ctx, t.page, "image", c.Flow.ImageModel, c.Flow.Aspect, 0); err != nil {
		return "", err
	}
	extensions, err := mime.ExtensionsByType(c.Flow.Reference.MIME)
	if err != nil || len(extensions) == 0 || !strings.HasPrefix(c.Flow.Reference.MIME, "image/") {
		return "", preflightError("Tipo da referência inválido.")
	}
	staged := filepath.Join(filepath.Dir(path), c.AttemptID+extensions[0])
	if err = os.WriteFile(staged, raw, 0o600); err != nil {
		return "", err
	}
	defer os.Remove(staged)
	result, err := ObserveAction(ctx, t.page, FlowRPCRequest{RPCID: "maseQ", ProjectID: c.Flow.ProjectID}, func() error {
		t.imageSent = true
		return t.page.UploadFilesViaChooser(ctx, uploadTriggerJS, []string{staged})
	})
	if err != nil {
		return "", err
	}
	if result.MediaID == nil {
		return "", NewExecutionError("flow_upload_unconfirmed", "O Flow não confirmou o upload.", false, false)
	}
	return *result.MediaID, nil
}

const uploadTriggerJS = `(async()=>{const visible=e=>e.getBoundingClientRect().width>0;const find=(role,name)=>[...document.querySelectorAll(role)].find(e=>visible(e)&&(e.getAttribute('aria-label')||e.textContent).trim()===name);const add=find('button','Add media menu');if(!add)return false;add.click();for(let i=0;i<60;i++){const upload=find('[role="menuitem"]','Upload');if(upload){upload.click();return true}await new Promise(r=>setTimeout(r,100))}return false})()`

func (t *takeRun) generateVideo(ctx context.Context, frame RPCImage) error {
	c := t.command
	if _, err := ApplyGenerationSettings(ctx, t.page, "video", c.Flow.VideoModel, c.Flow.Aspect, c.Flow.MaxVideoCredits); err != nil {
		return err
	}
	if err := AttachImage(ctx, t.page, frame, true); err != nil {
		return err
	}
	if err := browser.SetExactPrompt(ctx, t.page, c.Original.VideoPrompt, 10*time.Second); err != nil {
		return err
	}
	accepted, err := ObserveAction(ctx, t.page, FlowRPCRequest{RPCID: "eb1hJf", ProjectID: c.Flow.ProjectID, MediaKind: "video"}, func() error { t.videoSent = true; return ClickStartGeneration(ctx, t.page) })
	if err != nil {
		return err
	}
	if accepted.OperationID == "" {
		return NewExecutionError("flow_video_unconfirmed", "Operação de vídeo não confirmada.", false, false)
	}
	if err = t.checkpoint("video_submitted", "", accepted.OperationID, "", ""); err != nil {
		return err
	}
	media, url, err := WaitForRPCVideo(ctx, t.page, c.Flow.ProjectID, accepted.OperationID)
	if err != nil {
		return err
	}
	if err = t.checkpoint("video_ready", media, "", "", ""); err != nil {
		return err
	}
	if err = t.progress("download_pending", nil, nil); err != nil {
		return err
	}
	var checkpointErr error
	download, err := DownloadClip(ctx, t.page, t.cfg.DownloadsDir, c.Flow.Output, c.AttemptID, url, func(id string) { checkpointErr = t.checkpoint("download_started", "", "", "", id) })
	if err != nil {
		return err
	}
	if checkpointErr != nil {
		return checkpointErr
	}
	relative, _ := filepath.Rel(t.cfg.DownloadsDir, download.FilePath)
	return t.progress("completed", &queue.QueueResult{ImageMediaID: frame.MediaID, VideoMediaID: media, OperationID: accepted.OperationID, DownloadID: download.DownloadID, FilePath: download.FilePath, RelativePath: filepath.ToSlash(relative), FileSize: download.FileSize, CompletedAt: time.Now().UnixMilli()}, nil)
}
