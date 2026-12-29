package orders

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"zappex/internal/batches"
	"zappex/internal/materials"
	"zappex/internal/security"
)

var shaPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Production is a final, agent-authored plan. It cannot carry execution authority.
type Production struct {
	ContextHash string  `json:"contextHash,omitempty"`
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ReferenceID string  `json:"referenceId"`
	ImageModel  string  `json:"imageModel"`
	VideoModel  string  `json:"videoModel"`
	Scenes      []Scene `json:"scenes"`
}

type Scene struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ImagePrompt    string `json:"imagePrompt,omitempty"`
	ReuseImageFrom string `json:"reuseImageFrom,omitempty"`
	VideoPrompt    string `json:"videoPrompt"`
	Copy           string `json:"copy,omitempty"`
}

func (p *Production) normalize() error {
	if p.ContextHash != "" && !shaPattern.MatchString(p.ContextHash) {
		return security.BadRequest("contextHash deve conter o SHA-256 retornado pelo contexto criativo.")
	}
	p.Name = strings.TrimSpace(p.Name)
	if uuid.Validate(p.ID) != nil || len(p.ID) != 36 || uuid.Validate(p.ReferenceID) != nil || p.Name == "" || len([]rune(p.Name)) > 100 {
		return security.BadRequest("Informe UUIDs de produção e referência, e um nome de até 100 caracteres.")
	}
	if p.ImageModel == "" {
		p.ImageModel = DefaultImageModel
	}
	if p.VideoModel == "" {
		p.VideoModel = DefaultOrderVideoModel
	}
	if !isValidImageModel(p.ImageModel) || !isValidVideoModel(p.VideoModel) {
		return security.BadRequest("Modelo não suportado. Consulte o catálogo do Flow.")
	}
	if len(p.Scenes) < 1 || len(p.Scenes) > 18 {
		return security.BadRequest("Informe entre 1 e 18 cenas por produção.")
	}
	return nil
}

func (p Production) takes(mat materials.Material) ([]compiledTake, error) {
	seen := map[string]batches.ImportTake{}
	var takes []compiledTake
	for i, scene := range p.Scenes {
		if _, ok := seen[scene.ID]; ok || !sceneIDPattern.MatchString(scene.ID) || strings.TrimSpace(scene.Name) == "" || len([]rune(scene.Name)) > 100 {
			return nil, security.BadRequest("Cada cena exige um ID único e um nome curto.")
		}
		prompts, source, err := scene.resolve(seen)
		if err != nil {
			return nil, err
		}
		// Preserve deterministic IDs for productions created before the rename.
		id, err := batches.StableImportID([]string{"flashflow-scene-v1", p.ID, scene.ID})
		if err != nil {
			return nil, err
		}
		take := batches.ImportTake{ID: id, Product: p.Name, Video: "direct · " + p.Name, Take: scene.Name, Reference: MaterialFilename(mat), Original: prompts,
			ImageModel: p.ImageModel, VideoModel: p.VideoModel, Aspect: "9:16", ReuseImageFrom: source,
			Output: &batches.TakeOutput{GroupID: p.ID, Filename: fmt.Sprintf("%02d-Cena.mp4", i+1)}}
		seen[scene.ID] = take
		takes = append(takes, compiledTake{variationID: p.ID, refMaterial: mat, importTake: take})
	}
	return takes, nil
}

func (s Scene) resolve(seen map[string]batches.ImportTake) (batches.OriginalPrompts, string, error) {
	prompts := batches.OriginalPrompts{ImagePrompt: s.ImagePrompt, VideoPrompt: s.VideoPrompt, Copy: s.Copy}
	if err := validatePrompt(s.VideoPrompt); err != nil {
		return prompts, "", err
	}
	if !strings.Contains(s.VideoPrompt, s.Copy) {
		return prompts, "", security.BadRequest("A fala deve constar exatamente no prompt do vídeo.")
	}
	if s.ReuseImageFrom == "" {
		return prompts, "", validatePrompt(s.ImagePrompt)
	}
	src, ok := seen[s.ReuseImageFrom]
	if !ok || src.ReuseImageFrom != "" || s.ImagePrompt != "" {
		return prompts, "", security.BadRequest("A reutilização exige uma cena geradora anterior e nenhum prompt de imagem adicional.")
	}
	prompts.ImagePrompt = src.Original.ImagePrompt
	return prompts, src.ID, nil
}

// CreateProduction writes only the immutable preparation. Approval goes through the existing queue.
func CreateProduction(ctx context.Context, database *sql.DB, p Production) (Summary, error) {
	if err := p.normalize(); err != nil {
		return Summary{}, err
	}
	mat, err := materials.Get(ctx, database, p.ReferenceID)
	if err != nil || !mat.Available || !isImageMIME(mat.MIME) {
		return Summary{}, security.BadRequest("Importe primeiro uma imagem de referência disponível.")
	}
	takes, err := p.takes(mat)
	if err != nil {
		return Summary{}, err
	}
	commands, err := chunkTakesIntoCommands(Summary{ID: p.ID, Name: p.Name}, "", 0, takes, nil)
	if err != nil {
		return Summary{}, err
	}
	plan := freeze(OrderPublication{}, commands)
	body := struct {
		Production
		Products []OrderProduct `json:"products"`
	}{p, []OrderProduct{{ID: p.ID, Name: p.Name, ReferenceID: mat.ID, Materials: []string{mat.ID}, Groups: []OrderGroup{}}}}
	raw, err := MarshalCompactJSON(body)
	if err != nil {
		return Summary{}, err
	}
	hash, err := ContentHash(body)
	if err != nil {
		return Summary{}, err
	}
	if err := storeProduction(ctx, database, p, raw, hash, plan); err != nil {
		return Summary{}, err
	}
	return readSingleOrder(ctx, database, p.ID)
}

func storeProduction(ctx context.Context, database *sql.DB, p Production, raw, hash string, plan frozenPlan) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existing string
	err = tx.QueryRowContext(ctx, "SELECT body_hash FROM production_orders WHERE id=?", p.ID).Scan(&existing)
	if err == nil {
		if existing != hash {
			return security.Conflict("O UUID já identifica outra produção.")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	cycle, err := currentOrderCycle(ctx, tx)
	if err != nil {
		return err
	}
	number, err := nextOrderNumber(ctx, tx, cycle)
	if err != nil {
		return err
	}
	prepared, err := MarshalCompactJSON(plan)
	if err != nil {
		return err
	}
	digest, err := ContentHash(plan)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, `INSERT INTO production_orders(id,body,body_hash,state,created_at,public_number,number_cycle,preparation,preparation_hash)
 VALUES(?,?,?,'prepared',?,?,?,?,?)`, p.ID, raw, hash, now, number, cycle, prepared, digest); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO order_materials(order_id,material_id) VALUES(?,?)", p.ID, p.ReferenceID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO order_preparations(order_id,hash,body,created_at) VALUES(?,?,?,?)", p.ID, digest, prepared, now); err != nil {
		return err
	}
	return tx.Commit()
}
