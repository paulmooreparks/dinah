package workspaces

import (
	"context"
	"strconv"
)

type TemplateFinding struct {
	ItemID string `json:"itemId,omitempty"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type TemplateValidation struct {
	Digest   string            `json:"digest"`
	ItemIDs  []string          `json:"itemIds"`
	Findings []TemplateFinding `json:"findings"`
}

// ValidateTemplate performs the same package validation used before planning.
// It observes no workspace, source provider, conversation or target filesystem.
func ValidateTemplate(ctx context.Context, data []byte) (TemplateValidation, error) {
	if err := ctx.Err(); err != nil {
		return TemplateValidation{}, err
	}
	pkg, err := ReadTemplate(data)
	if err != nil {
		return TemplateValidation{}, err
	}
	if err := ctx.Err(); err != nil {
		return TemplateValidation{}, err
	}
	t := pkg.Template
	result := TemplateValidation{Digest: pkg.Digest, ItemIDs: []string{}, Findings: []TemplateFinding{}}
	for _, source := range t.Sources {
		result.ItemIDs = append(result.ItemIDs, source.ID)
	}
	if t.Folder != nil {
		for _, dir := range t.Folder.Directories {
			result.ItemIDs = append(result.ItemIDs, "directory:"+dir)
		}
		for _, file := range t.Folder.Files {
			result.ItemIDs = append(result.ItemIDs, file.ID)
		}
	}
	if t.Team != nil {
		result.ItemIDs = append(result.ItemIDs, t.Team.Lead.ID)
		for _, role := range t.Team.Members {
			result.ItemIDs = append(result.ItemIDs, role.ID)
		}
		for _, group := range t.Team.Groups {
			result.ItemIDs = append(result.ItemIDs, group.ID)
		}
		for n := range t.Team.Budgets {
			result.ItemIDs = append(result.ItemIDs, "@budget:"+strconv.Itoa(n))
		}
	}
	return result, nil
}
