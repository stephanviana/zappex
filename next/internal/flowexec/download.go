package flowexec

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/queue"
	"github.com/google/uuid"
)

const downloadStartTimeout = 45 * time.Second

// DownloadResult reports verified MP4 output metadata for a completed take.
type DownloadResult struct {
	FilePath   string `json:"filePath"`
	DownloadID string `json:"downloadId"`
	MimeType   string `json:"mimeType"`
	FileSize   int64  `json:"fileSize"`
}

// AttemptReceipts enforces single-use attempt files and verified reference file reads.
type AttemptReceipts struct {
	home string
}

// NewAttemptReceipts binds receipts and cached references to browserHome.
func NewAttemptReceipts(browserHome string) *AttemptReceipts {
	return &AttemptReceipts{home: browserHome}
}

// Record creates an exclusive attempt receipt file, failing if attemptID was already handled.
func (r *AttemptReceipts) Record(attemptID string) error {
	if _, err := uuid.Parse(attemptID); err != nil {
		return NewExecutionError("attempt_id_invalid", "attemptId inválido.", true, false)
	}
	dir := filepath.Join(r.home, "attempts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, attemptID+".json")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return NewExecutionError("attempt_receipt_failed", "A tentativa já foi recebida ou seu recibo não pôde ser persistido. Confira o histórico antes de qualquer novo envio.", true, false)
	}
	raw, _ := json.Marshal(map[string]any{"attemptId": attemptID, "receivedAt": time.Now().UnixMilli()})
	if _, err = f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// ReferencePath validates and returns the cached reference file path inside browserHome/references/.
func (r *AttemptReceipts) ReferencePath(assetID string) (string, error) {
	if _, err := uuid.Parse(assetID); err != nil {
		return "", NewExecutionError("reference_id_invalid", "assetId inválido.", true, false)
	}
	path := filepath.Join(r.home, "references", assetID+".bin")
	if _, err := os.Stat(path); err != nil {
		return "", NewExecutionError("reference_missing", "Material de referência aprovado não encontrado em disco.", true, false)
	}
	return path, nil
}

// ValidateDownloadHost enforces strict HTTPS CDN hostnames allowed for Flow video downloads.
func ValidateDownloadHost(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return NewExecutionError("flow_download_untrusted_url", "URL de vídeo inválida para download.", false, false)
	}
	host := strings.ToLower(u.Hostname())
	if host == "flow.google.com" || host == "flow-content.google" ||
		strings.HasSuffix(host, ".googleusercontent.com") || strings.HasSuffix(host, ".googlevideo.com") {
		return nil
	}
	return NewExecutionError("flow_download_untrusted_url", "Host não autorizado para download do vídeo: "+host, false, false)
}

// DownloadClip uses Chrome's native Browser download pipeline, validates GUID, exact size & MP4 ftyp header, and saves without overwriting.
func DownloadClip(
	ctx context.Context,
	sess *browser.PageSession,
	downloadsDir string,
	output *queue.FlowOutput,
	attemptID string,
	videoURL string,
	onDownloadStarted func(downloadID string),
) (DownloadResult, error) {
	if err := ValidateDownloadHost(videoURL); err != nil {
		return DownloadResult{}, err
	}
	if _, err := uuid.Parse(attemptID); err != nil {
		return DownloadResult{}, NewExecutionError("attempt_id_invalid", "attemptId inválido para download.", false, false)
	}
	targetPath, err := resolveOutputTarget(downloadsDir, output, attemptID)
	if err != nil {
		return DownloadResult{}, err
	}
	if _, err := os.Stat(targetPath); err == nil {
		return DownloadResult{}, NewExecutionError("download_destination_exists", "O arquivo MP4 de destino já existe: "+targetPath, false, false)
	}

	frameID, err := sess.MainFrameID(ctx)
	if err != nil {
		return DownloadResult{}, NewExecutionError("download_frame_missing", fmt.Sprintf("Frame principal indisponível para download: %v", err), false, false)
	}

	stagingDir, err := os.MkdirTemp("", "flashflow-dl-*")
	if err != nil {
		return DownloadResult{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := sess.Client().Call(ctx, "", "Browser.setDownloadBehavior", map[string]any{
		"behavior":      "allowAndName",
		"downloadPath":  stagingDir,
		"eventsEnabled": true,
	}, nil); err != nil {
		return DownloadResult{}, NewExecutionError("download_behavior_failed", fmt.Sprintf("Não foi possível configurar downloads no Chrome: %v", err), false, false)
	}
	defer func() {
		bg, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = sess.Client().Call(bg, "", "Browser.setDownloadBehavior", map[string]any{"behavior": "default"}, nil)
	}()

	dlEvents, cancelDL := sess.Client().Subscribe("", "Browser.download", true)
	defer cancelDL()

	expectedName := attemptID + ".mp4"
	var fetchRes struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := sess.CallJS(ctx, triggerBlobDownloadJS, []any{videoURL, expectedName}, &fetchRes); err != nil || !fetchRes.OK {
		msg := fetchRes.Error
		if err != nil {
			msg = err.Error()
		}
		return DownloadResult{}, NewExecutionError("download_fetch_failed", "Falha ao baixar fluxo MP4 pelo Chrome: "+msg, false, false)
	}

	guid, totalBytes, err := waitForBrowserDownload(ctx, dlEvents, frameID, expectedName, onDownloadStarted)
	if err != nil {
		return DownloadResult{}, err
	}

	stagedFile := filepath.Join(stagingDir, guid)
	if _, statErr := os.Stat(stagedFile); statErr != nil {
		stagedFile = filepath.Join(stagingDir, expectedName)
	}
	size, err := verifyAndCopyMP4(stagedFile, targetPath, totalBytes)
	if err != nil {
		return DownloadResult{}, err
	}
	return DownloadResult{
		FilePath:   targetPath,
		DownloadID: guid,
		MimeType:   "video/mp4",
		FileSize:   size,
	}, nil
}

const triggerBlobDownloadJS = `async (videoUrl, filename) => {
	try {
		const res = await fetch(videoUrl, { credentials: "include" });
		if (!res.ok) return { ok: false, error: "HTTP " + res.status };
		const blob = await res.blob();
		const blobUrl = URL.createObjectURL(blob);
		const a = document.createElement("a");
		a.href = blobUrl;
		a.download = filename;
		document.body.appendChild(a);
		a.click();
		a.remove();
		setTimeout(() => URL.revokeObjectURL(blobUrl), 60000);
		return { ok: true };
	} catch (err) {
		return { ok: false, error: String(err && err.message || err) };
	}
}`

func waitForBrowserDownload(
	ctx context.Context,
	events <-chan browser.CDPEvent,
	expectedFrameID string,
	expectedFilename string,
	onDownloadStarted func(string),
) (guid string, totalBytes int64, err error) {
	deadline := time.Now().Add(downloadStartTimeout)
	for guid == "" {
		rem := time.Until(deadline)
		if rem <= 0 {
			return "", 0, NewExecutionError("download_start_timeout", "O Chrome não iniciou o download do MP4 dentro de 45s.", false, false)
		}
		timer := time.NewTimer(rem)
		select {
		case ev := <-events:
			timer.Stop()
			if ev.Method != "Browser.downloadWillBegin" {
				continue
			}
			var began struct {
				FrameID           string `json:"frameId"`
				GUID              string `json:"guid"`
				URL               string `json:"url"`
				SuggestedFilename string `json:"suggestedFilename"`
			}
			if json.Unmarshal(ev.Params, &began) != nil {
				continue
			}
			if began.FrameID != expectedFrameID || began.SuggestedFilename != expectedFilename || !strings.HasPrefix(began.URL, "blob:"+browser.FlowOrigin+"/") || began.GUID == "" {
				continue
			}
			guid = began.GUID
			if onDownloadStarted != nil {
				onDownloadStarted(guid)
			}
		case <-timer.C:
			return "", 0, NewExecutionError("download_start_timeout", "O Chrome não iniciou o download do MP4 dentro de 45s.", false, false)
		case <-ctx.Done():
			timer.Stop()
			return "", 0, ctx.Err()
		}
	}

	progressDeadline := time.Now().Add(ResponseTimeout)
	for time.Now().Before(progressDeadline) {
		timer := time.NewTimer(time.Until(progressDeadline))
		select {
		case ev := <-events:
			timer.Stop()
			if ev.Method != "Browser.downloadProgress" {
				continue
			}
			var prog struct {
				GUID          string  `json:"guid"`
				TotalBytes    float64 `json:"totalBytes"`
				ReceivedBytes float64 `json:"receivedBytes"`
				State         string  `json:"state"`
			}
			if json.Unmarshal(ev.Params, &prog) != nil || prog.GUID != guid {
				continue
			}
			switch prog.State {
			case "completed":
				if prog.TotalBytes <= 0 || prog.ReceivedBytes != prog.TotalBytes {
					return "", 0, NewExecutionError("download_size_mismatch", "O download terminou no Chrome com tamanho divergente.", false, false)
				}
				return guid, int64(prog.TotalBytes), nil
			case "canceled":
				return "", 0, NewExecutionError("download_canceled", "O download do MP4 foi cancelado pelo navegador.", false, false)
			}
		case <-timer.C:
			return "", 0, NewExecutionError("download_progress_timeout", "O download do Chrome não concluiu dentro do tempo limite.", false, false)
		case <-ctx.Done():
			timer.Stop()
			return "", 0, ctx.Err()
		}
	}
	return "", 0, NewExecutionError("download_progress_timeout", "O download do Chrome não concluiu dentro do tempo limite.", false, false)
}

func resolveOutputTarget(downloadsDir string, output *queue.FlowOutput, attemptID string) (string, error) {
	videosRoot := filepath.Join(downloadsDir, "Flow", "Videos")
	if output == nil || output.Directory == "" || output.Filename == "" {
		return filepath.Join(videosRoot, "recoveries", attemptID+".mp4"), nil
	}
	cleanDir := filepath.Clean(output.Directory)
	cleanFile := filepath.Base(filepath.Clean(output.Filename))
	if output.Root != "Flow" || !strings.HasPrefix(filepath.ToSlash(cleanDir), "Videos/") || filepath.IsAbs(cleanDir) || strings.Contains(output.Directory, "\\") || strings.Contains(output.Filename, "\\") || cleanFile != output.Filename || !strings.HasSuffix(strings.ToLower(cleanFile), ".mp4") {
		return "", NewExecutionError("download_destination_invalid", "Caminho de saída MP4 inválido.", false, false)
	}
	return filepath.Join(downloadsDir, "Flow", cleanDir, cleanFile), nil
}

func verifyAndCopyMP4(srcPath, dstPath string, expectedSize int64) (int64, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return 0, NewExecutionError("download_file_missing", fmt.Sprintf("Arquivo baixado ausente no staging: %v", err), false, false)
	}
	if info.Size() != expectedSize || info.Size() < 12 {
		return 0, NewExecutionError("download_size_mismatch", fmt.Sprintf("Arquivo baixado (%d bytes) diverge do esperado (%d bytes).", info.Size(), expectedSize), false, false)
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return 0, err
	}
	defer src.Close()

	var header [12]byte
	if _, err := io.ReadFull(src, header[:]); err != nil {
		return 0, NewExecutionError("download_invalid_mp4", "Arquivo MP4 incompleto.", false, false)
	}
	if string(header[4:8]) != "ftyp" {
		return 0, NewExecutionError("download_invalid_mp4", "O arquivo baixado não possui cabeçalho MP4 (ftyp).", false, false)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return 0, err
	}
	var suffix [6]byte
	_, _ = rand.Read(suffix[:])
	tmpDst := filepath.Join(filepath.Dir(dstPath), ".flashflow-"+hex.EncodeToString(suffix[:])+".tmp")
	outFile, err := os.OpenFile(tmpDst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpDst)
		}
	}()
	written, err := io.Copy(outFile, src)
	if err != nil {
		_ = outFile.Close()
		return 0, err
	}
	if err := outFile.Sync(); err != nil {
		_ = outFile.Close()
		return 0, err
	}
	if err := outFile.Close(); err != nil {
		return 0, err
	}
	if written != expectedSize {
		return 0, NewExecutionError("download_size_mismatch", "Bytes copiados para destino divergem do arquivo baixado.", false, false)
	}
	// Never overwrite destination files.
	if err := linkExclusive(tmpDst, dstPath); err != nil {
		return 0, NewExecutionError("download_destination_exists", fmt.Sprintf("Falha ao gravar MP4 sem sobrescrita em %s: %v", dstPath, err), false, false)
	}
	cleanupTmp = false
	_ = os.Remove(tmpDst)
	return written, nil
}

func linkExclusive(src, dst string) error {
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("destination exists")
	}
	// Cross-device fallback using O_EXCL copy.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
