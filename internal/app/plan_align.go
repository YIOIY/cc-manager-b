package app

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"cc-manager/internal/errs"
	"cc-manager/internal/supplier"
)

// planRenameAliases maps retired Claude SKUs onto the current console catalog.
var planRenameAliases = map[string]string{
	"claude/cc-max-5x":  "claude/cc-max",
	"claude/cc-max-20x": "claude/cc-ultra",
}

func planMatchKey(plan string) string {
	s := strings.ToLower(strings.TrimSpace(plan))
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

// alignPlanToCatalog returns the live catalog model_name for plan when the
// catalog contains an equivalent SKU. Exact catalog values win; otherwise
// case and space/hyphen spelling are ignored, then retired names are mapped.
func alignPlanToCatalog(plan string, catalog []string) string {
	plan = strings.TrimSpace(plan)
	if plan == "" || len(catalog) == 0 {
		return plan
	}
	for _, name := range catalog {
		if name == plan {
			return plan
		}
	}
	key := planMatchKey(plan)
	for _, name := range catalog {
		if planMatchKey(name) == key {
			return name
		}
	}
	if renamed, ok := planRenameAliases[key]; ok {
		want := planMatchKey(renamed)
		for _, name := range catalog {
			if planMatchKey(name) == want {
				return name
			}
		}
	}
	return plan
}

func catalogNamesForVendor(models []supplier.WebModel, vendor string) []string {
	out := make([]string, 0, len(models))
	seen := map[string]bool{}
	for _, m := range models {
		if !modelMatchesVendor(m, vendor) || seen[m.ModelName] {
			continue
		}
		seen[m.ModelName] = true
		out = append(out, m.ModelName)
	}
	return out
}

const submitCatalogTimeout = 5 * time.Second

// alignPlanForSubmit rewrites plan to the connection's live catalog name.
// Catalog fetch failures leave the submitted value unchanged.
func (a *App) alignPlanForSubmit(ctx context.Context, connectionID, vendor, plan string) string {
	plan = strings.TrimSpace(plan)
	if plan == "" || connectionID == "" {
		return plan
	}
	callCtx, cancel := context.WithTimeout(ctx, submitCatalogTimeout)
	defer cancel()
	client, _, err := a.webClientFor(callCtx, connectionID)
	if err != nil {
		slog.Warn("submit keeping original plan", "connection", connectionID, "stage", "web_client", "error", errs.Sanitize(err.Error()))
		return plan
	}
	models, err := client.ListModels(callCtx)
	if err != nil {
		slog.Warn("submit keeping original plan", "connection", connectionID, "stage", "list_models", "error", errs.Sanitize(err.Error()))
		return plan
	}
	aligned := alignPlanToCatalog(plan, catalogNamesForVendor(models, oauthProviderKey(vendor)))
	if aligned != plan {
		slog.Info("submit matched plan to catalog", "connection", connectionID, "vendor", vendor)
	}
	return aligned
}
