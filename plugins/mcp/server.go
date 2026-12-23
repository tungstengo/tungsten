package mcp

import (
	"context"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// serve answers one message of an assistant. Nothing is kept between two:
// every request brings the key, and is checked from the start.
func (p *Plugin[U]) serve(r *web.Request) *web.Response {
	server := mcp.NewServer(&mcp.Implementation{Name: "tungsten", Title: "Tungsten admin panel"}, &mcp.ServerOptions{
		Capabilities: &mcp.ServerCapabilities{},
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_resources",
		Description: "The kinds of records this user may read, with the columns of each.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, resourceList, error) {
		return nil, p.readable(r), nil
	})
	return web.WrapHandler(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: 256 << 10,
		// The app often sits behind a proxy on the same machine, which this
		// protection takes for an attack. signIn refuses pages of other
		// sites, and a page has no key.
		DisableLocalhostProtection: true,
	}))(r)
}

type resourceList struct {
	Resources []resourceInfo `json:"resources"`
}

type resourceInfo struct {
	Resource string       `json:"resource" jsonschema:"the name the other tools take"`
	Label    string       `json:"label"`
	Columns  []columnInfo `json:"columns"`
}

type columnInfo struct {
	Column string `json:"column"`
	Label  string `json:"label,omitempty"`
	Type   string `json:"type"`
}

// readable are the plugin's resources that r's user may view, as they see
// them.
func (p *Plugin[U]) readable(r *web.Request) resourceList {
	out := resourceList{Resources: []resourceInfo{}}
	for _, slug := range p.resources {
		about, ok := admin.AboutResource(r, slug)
		if !ok {
			continue
		}
		info := resourceInfo{Resource: slug, Label: about.Label, Columns: []columnInfo{}}
		for _, c := range about.Columns {
			info.Columns = append(info.Columns, columnInfo{Column: c.Name, Label: c.Label, Type: c.Type})
		}
		out.Resources = append(out.Resources, info)
	}
	return out
}
