package report

import (
	_ "embed"
	"encoding/json"
	"html"
	"strings"

	"github.com/phin-tech/eww-gross/internal/model"
)

//go:embed template.html
var htmlTemplate string

// RenderHTML emits a single self-contained offline interactive HTML hygiene report.
func RenderHTML(r model.Report) (string, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	safeJSON := strings.ReplaceAll(string(raw), "</", `<\/`)
	title := "eww-gross — " + html.EscapeString(r.Repo)
	out := strings.ReplaceAll(htmlTemplate, "__TITLE__", title)
	out = strings.ReplaceAll(out, "__EWW_GROSS_JSON__", safeJSON)
	return out, nil
}
