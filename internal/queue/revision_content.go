package queue

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf16"

	"flashflow/internal/security"
)

func revisionContent(ctx context.Context, db *sql.DB, task TaskRecord, sub TakeRevisionSubmission) (RevisionContent, error) {
	content := RevisionContent{OriginalPrompts: sub.Original, Reason: "Revisão solicitada"}
	if sub.Content != nil {
		if sub.Original.ImagePrompt != "" || sub.Original.VideoPrompt != "" || sub.Original.Copy != "" {
			return content, security.BadRequest("Informe somente content.")
		}
		content = *sub.Content
	}
	if content.ImagePrompt != "" && content.ImagePrompt != task.Input.Original.ImagePrompt {
		return content, security.BadRequest("Revisão não altera o prompt de imagem.")
	}
	content.ImagePrompt = task.Input.Original.ImagePrompt
	if strings.Contains(content.VideoPrompt, "{{") || strings.Contains(content.VideoPrompt, "[INSERIR") || strings.TrimSpace(content.VideoPrompt) == "" || strings.TrimSpace(content.Reason) == "" ||
		len(utf16.Encode([]rune(content.Copy))) > 4096 || len(utf16.Encode([]rune(content.VideoPrompt))) > 4096 || len([]rune(content.Reason)) > 1000 ||
		!strings.Contains(content.VideoPrompt, content.Copy) {
		return content, security.BadRequest("Informe motivo e prompt final, contendo exatamente a fala quando houver, dentro dos limites.")
	}
	if task.Input.Flow != nil && task.Input.Flow.Output != nil {
		var protected int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM production_orders o
 JOIN order_dispatches d ON d.order_id=o.id JOIN dispatch_commands c ON c.id=d.dispatch_id,
 json_each(c.body,'$.manifest.tasks') t,json_each(o.preparation,'$.products') p,
 json_each(p.value,'$.variations') v
 WHERE d.batch_id=? AND json_extract(v.value,'$.id')=json_extract(t.value,'$.output.groupId')
 AND json_extract(v.value,'$.cloneVideo.mode')='preserve-copy'
 AND json_extract(t.value,'$.original.copy')=?`, task.BatchID, task.Input.Original.Copy).Scan(&protected)
		if err != nil {
			return content, err
		}
		if protected > 0 && content.Copy != task.Input.Original.Copy {
			return content, security.Conflict("preserve-copy exige a fala original.")
		}
	}
	return content, nil
}
