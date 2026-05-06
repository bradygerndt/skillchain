package adapters

import "testing"

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantFields map[string]string
		wantBody   string
		wantErr    bool
	}{
		{
			name:       "no frontmatter returns full content as body",
			input:      "just a body",
			wantFields: map[string]string{},
			wantBody:   "just a body",
		},
		{
			name:  "complete frontmatter",
			input: "---\nname: review\ndescription: Review code\n---\nbody here",
			wantFields: map[string]string{
				"name":        "review",
				"description": "Review code",
			},
			wantBody: "body here",
		},
		{
			name:  "double-quoted values",
			input: "---\nname: \"my skill\"\n---\n",
			wantFields: map[string]string{
				"name": "my skill",
			},
			wantBody: "",
		},
		{
			name:  "single-quoted values",
			input: "---\nname: 'my skill'\n---\n",
			wantFields: map[string]string{
				"name": "my skill",
			},
			wantBody: "",
		},
		{
			name:  "value containing colon",
			input: "---\ndescription: Review code: security and style\n---\n",
			wantFields: map[string]string{
				"description": "Review code: security and style",
			},
			wantBody: "",
		},
		{
			name:  "model with colon (ollama model names)",
			input: "---\nmodel: codellama:7b\n---\n",
			wantFields: map[string]string{
				"model": "codellama:7b",
			},
			wantBody: "",
		},
		{
			name:    "unclosed delimiter returns error",
			input:   "---\nname: review\n",
			wantErr: true,
		},
		{
			name:  "leading newline after closing delimiter is stripped",
			input: "---\nname: review\n---\n\nbody starts here",
			wantFields: map[string]string{
				"name": "review",
			},
			wantBody: "body starts here",
		},
		{
			name:       "empty input",
			input:      "",
			wantFields: map[string]string{},
			wantBody:   "",
		},
		{
			name:  "multiline body preserved",
			input: "---\nname: x\n---\nline one\nline two\nline three",
			wantFields: map[string]string{"name": "x"},
			wantBody:   "line one\nline two\nline three",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fm, err := parseFrontmatter(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseFrontmatter() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			for k, want := range tc.wantFields {
				if got := fm.Fields[k]; got != want {
					t.Errorf("Fields[%q] = %q, want %q", k, got, want)
				}
			}
			if fm.Body != tc.wantBody {
				t.Errorf("Body = %q, want %q", fm.Body, tc.wantBody)
			}
		})
	}
}
