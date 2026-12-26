package ollama

const (
	MaxFindingsPerFile = 20
	MaxSummaryLength   = 1000
	MaxTitleLength     = 200
	MaxTextLength      = 2000

	// cutOffAttempts is how many times a review is tried when the model hits
	// the output-token limit.
	cutOffAttempts = 2

	// maxResponseBytes caps how much of an Ollama response is read.
	maxResponseBytes = 1 << 20
)

// reviewSchema constrains the shape of the model's output. It does not make
// findings true; ValidateFindings still checks them against the diff.
var reviewSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"summary": map[string]any{
			"type":      "string",
			"maxLength": MaxSummaryLength,
		},
		"findings": map[string]any{
			"type":     "array",
			"maxItems": MaxFindingsPerFile,
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file": map[string]any{
						"type": "string",
					},
					"line": map[string]any{
						"type":    "integer",
						"minimum": 1,
					},
					"severity": map[string]any{
						"type": "string",
						"enum": []string{"critical", "high", "medium", "low"},
					},
					"category": map[string]any{
						"type": "string",
						"enum": []string{"bug", "security", "performance", "reliability"},
					},
					"title": map[string]any{
						"type":      "string",
						"maxLength": MaxTitleLength,
					},
					"description": map[string]any{
						"type":      "string",
						"maxLength": MaxTextLength,
					},
					"suggestion": map[string]any{
						"type":      "string",
						"maxLength": MaxTextLength,
					},
				},
				"required": []string{
					"file", "line", "severity", "category",
					"title", "description", "suggestion",
				},
				"additionalProperties": false,
			},
		},
	},
	"required":             []string{"summary", "findings"},
	"additionalProperties": false,
}
