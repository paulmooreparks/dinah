package main

import "studio/internal/acp"

// Queued fresh-profile prompts are materialized against the active attachment.
// The original person's text and common attachment blocks stay unchanged.
func (a *App) rebindFoundationPrompt(s *Session, p prompt) (prompt, error) {
	if a.foundation == nil {
		return p, nil
	}
	instructions, err := a.providerSkillPrompt(s, p.Text())
	if err != nil {
		return p, err
	}
	blocks := p.Blocks()
	if len(blocks) == 0 {
		blocks, err = a.blocks(s, instructions, p.Pictures())
		if err != nil {
			return p, err
		}
	} else if blocks[0].Type == "text" {
		blocks[0].Text = instructions
	} else if instructions != "" {
		blocks = append([]acp.ContentBlock{{Type: "text", Text: instructions}}, blocks...)
	}
	return p.WithBlocks(blocks), nil
}
