package v2wizard

import (
	"context"
	"strconv"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// KitPrompts asks through the ccy-teams kit: gum for a line and a yes or no, the picker for a
// choice. It is the real side of Prompts.
type KitPrompts struct{ Kit *flow.Kit }

// Input asks one line.
func (p KitPrompts) Input(ctx context.Context, h ui.Heading, about, label, value string) (string, error) {
	if err := p.Kit.NeedGum(); err != nil {
		return "", err
	}
	return p.Kit.Gum.Input(ctx, h, about, label, value)
}

// Confirm asks a yes or no.
func (p KitPrompts) Confirm(ctx context.Context, h ui.Heading, question string, defaultYes bool) (bool, error) {
	if err := p.Kit.NeedGum(); err != nil {
		return false, err
	}
	return p.Kit.Gum.Confirm(ctx, h, question, defaultYes)
}

// Pick chooses one of options; Esc or the back row is ui.ErrLeave.
func (p KitPrompts) Pick(ctx context.Context, h ui.Heading, about string, options []string) (int, error) {
	tags := make([]string, len(options))
	for i := range options {
		tags[i] = strconv.Itoa(i)
	}
	picked, err := p.Kit.Choose(ctx, h, ui.PickSpec{
		Title: h.Trail(), Rows: options, Tags: tags, ExitLabel: "Back",
		Header: ui.Header("Enter choose   Esc or q back", about),
	})
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(picked.Tag)
}
