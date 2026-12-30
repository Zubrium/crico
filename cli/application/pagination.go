package cli

import (
	"context"
	"encoding/json"
	"fmt"

	config "github.com/Zubrium/crico/cli/domain"
)

// collectPages rejects missing pages, repeated cursors, and excessive traversals.
// Callers must never use a partial result to infer deletions.
func collectPages[T any](ctx context.Context, e Engine, c config.Config, service, method string, params map[string]any) ([]T, error) {
	query := make(map[string]any, len(params)+1)
	for k, v := range params {
		query[k] = v
	}
	seen := map[string]bool{}
	items := []T{}
	for n := 0; n < 100000; n++ {
		var page struct {
			Items []T             `json:"items"`
			Next  json.RawMessage `json:"next_cursor"`
		}
		if err := e.call(ctx, c, service, method, query, &page); err != nil {
			return nil, err
		}
		if page.Items == nil {
			return nil, fmt.Errorf("incomplete %s inventory", method)
		}
		items = append(items, page.Items...)
		if string(page.Next) == "null" {
			return items, nil
		}
		var cursor string
		if json.Unmarshal(page.Next, &cursor) != nil || cursor == "" || seen[cursor] {
			return nil, fmt.Errorf("invalid %s cursor", method)
		}
		seen[cursor] = true
		query["cursor"] = cursor
	}
	return nil, fmt.Errorf("%s pagination limit exceeded", method)
}

func (e Engine) inventory(ctx context.Context, c config.Config, service string, schema Schema, project string) ([]binding, error) {
	items, err := collectPages[binding](ctx, e, c, service, "resources.list", common(schema, project))
	if err != nil {
		return nil, err
	}
	addresses, keys := map[string]bool{}, map[string]bool{}
	for _, b := range items {
		if b.Project != project || b.Address == "" || b.Key == "" || b.Revision == "" || addresses[b.Address] || keys[b.Key] {
			return nil, fmt.Errorf("invalid resource inventory")
		}
		addresses[b.Address], keys[b.Key] = true, true
	}
	return items, nil
}
