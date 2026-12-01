package transform

import "testing"

func TestBuiltInTransformers(t *testing.T) {
	reg := NewDefaultRegistry()

	tests := []struct {
		id      string
		input   string
		want    string
		wantErr bool
	}{
		{id: "digits-only", input: "訂單編號：TW-456,789-A", want: "456789"},
		{id: "digits-only", input: "", want: ""},
		{id: "trim-space", input: "  hello  \r\n  world \t ", want: "hello\nworld"},
		{id: "single-line", input: "line1 \n\t  line2   line3", want: "line1 line2 line3"},
		{id: "json-pretty", input: `{"b":2,"a":1}`, want: "{\n  \"b\": 2,\n  \"a\": 1\n}"},
		{id: "json-pretty", input: `{invalid`, wantErr: true},
		{id: "json-minify", input: "{\n  \"a\": 1,\n  \"b\": \"hi\"\n}", want: `{"a":1,"b":"hi"}`},
		{id: "url-encode", input: "hello world & 中文", want: "hello+world+%26+%E4%B8%AD%E6%96%87"},
		{id: "url-decode", input: "hello+world+%26+%E4%B8%AD%E6%96%87", want: "hello world & 中文"},
		{id: "url-decode", input: "%ZZ", wantErr: true},
		{id: "base64-encode", input: "cliptonum", want: "Y2xpcHRvbnVt"},
		{id: "base64-decode", input: "Y2xpcHRvbnVt", want: "cliptonum"},
		{id: "base64-decode", input: "not-valid-b64!", wantErr: true},
		{id: "case-upper", input: "Hello Go 1.27", want: "HELLO GO 1.27"},
		{id: "case-lower", input: "Hello Go 1.27", want: "hello go 1.27"},
		{id: "case-snake", input: "helloWorldHTTPServer-v2", want: "hello_world_http_server_v2"},
		{id: "case-snake", input: "  My Test   String ", want: "my_test_string"},
		{id: "strip-ansi", input: "\x1b[31mError:\x1b[0m failed", want: "Error: failed"},
	}

	for _, tc := range tests {
		t.Run(tc.id+"_"+tc.input, func(t *testing.T) {
			tr, ok := reg.Get(tc.id)
			if !ok {
				t.Fatalf("transformer %q not registered", tc.id)
			}
			got, err := tr.Transform(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %q, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRegistryFilterAndRegex(t *testing.T) {
	reg := NewDefaultRegistry()

	matches := reg.Filter("json")
	if len(matches) != 2 {
		t.Fatalf("expected 2 json transformers, got %d", len(matches))
	}

	custom, err := NewRegex("no-vowels", "No Vowels", "Strip vowels", `[aeiouAEIOU]`, "")
	if err != nil {
		t.Fatalf("NewRegex failed: %v", err)
	}
	reg.Register(custom)

	got, err := custom.Transform("Clipboard")
	if err != nil {
		t.Fatalf("Transform failed: %v", err)
	}
	if got != "Clpbrd" {
		t.Fatalf("got %q, want %q", got, "Clpbrd")
	}

	if _, err := NewRegex("bad", "Bad", "", `[unclosed`, ""); err == nil {
		t.Fatal("expected error for invalid regex pattern")
	}
}
