package agent

import (
	"context"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

type collectionInput struct {
	Name        string `json:"name"`
	Provider    string `json:"provider" jsonschema:"web, linkedin, indeed, or handshake"`
	SearchQuery string `json:"search_query" jsonschema:"Search criteria to reuse with the user's approved discovery source"`
}

func addCollectionTools(server *mcp.Server, c *client) {
	const path = "catalog/collections"
	localOnly := false
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_external_collections", Description: "List private imported job collections, their saved search criteria, and counts of all listings and listings currently in catalog search.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &localOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, workflowResult, error) {
		var out workflowResult
		err := c.call(ctx, http.MethodGet, path, nil, &out)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "create_external_collection", Description: "Create a private collection and record the criteria for later discovery. This tool does not run an external search. Requires an automation connection.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &localOnly, IdempotentHint: true, OpenWorldHint: &localOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in collectionInput) (*mcp.CallToolResult, store.CatalogCollection, error) {
		var out store.CatalogCollection
		err := c.call(ctx, http.MethodPost, path, in, &out)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "update_external_collection", Description: "Replace a private collection's name, provider, and saved search criteria. Requires an automation connection.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &localOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		CollectionID int64 `json:"collection_id"`
		collectionInput
	}) (*mcp.CallToolResult, store.CatalogCollection, error) {
		var out store.CatalogCollection
		err := c.call(ctx, http.MethodPut, itemPath(path, in.CollectionID), in.collectionInput, &out)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "change_external_collection_members", Description: "Add or remove existing catalog listings in a private collection. Requires an automation connection.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &localOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		CollectionID int64   `json:"collection_id"`
		CatalogIDs   []int64 `json:"catalog_ids"`
		Action       string  `json:"action" jsonschema:"add or remove"`
	}) (*mcp.CallToolResult, store.CatalogCollection, error) {
		var out store.CatalogCollection
		body := map[string]any{"catalog_ids": in.CatalogIDs, "action": in.Action}
		err := c.call(ctx, http.MethodPost, itemPath(path, in.CollectionID)+"/members", body, &out)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "delete_external_collection", Description: "Remove the collection and its saved search criteria. Imported listings and saved jobs remain in Fistbump. Requires an automation connection.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &localOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		CollectionID int64 `json:"collection_id"`
	}) (*mcp.CallToolResult, workflowResult, error) {
		var out workflowResult
		err := c.call(ctx, http.MethodDelete, itemPath(path, in.CollectionID), nil, &out)
		return nil, out, err
	})
}
