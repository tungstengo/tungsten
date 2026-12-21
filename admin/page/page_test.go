package page_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// blockDef and pageDef read definitions as the panel does.
func blockDef(b page.Block) def.Block {
	return def.Bridges.Block.(func(page.Block) def.BlockParts[widget.Widget, column.Column, field.Field, action.Handler])(b).Def
}

func pageDef(p page.Page) def.Page {
	return def.Bridges.Page.(func(page.Page) def.PageParts[page.Block])(p).Def
}

func TestBlockSpecs(t *testing.T) {
	if s := blockDef(page.Form("send", "Send", nil).Confirm()); s.Confirm != "Run this?" {
		t.Errorf("default confirm: %q", s.Confirm)
	}
	if s := blockDef(page.Form("send", "Send", nil).Confirm("Send the mail?").Description("To everyone")); s.Confirm != "Send the mail?" || s.Description != "To everyone" {
		t.Errorf("confirm, description: %+v", s)
	}
	if s := blockDef(page.Markdown("x").EmptyText("Nothing yet").Half()); s.Empty != "Nothing yet" || !s.Half {
		t.Errorf("empty, half: %+v", s)
	}
	if s := pageDef(page.New("tools", "Tools").Description("Handy things").Group("System")); s.Description != "Handy things" || s.Group != "System" || s.Slug != "tools" {
		t.Errorf("page: %+v", s)
	}
}
