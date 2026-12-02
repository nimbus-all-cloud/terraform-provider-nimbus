package client

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const testReport = `{
  "id": "mkt_test123",
  "status": "passed",
  "execution_engine": "terraform",
  "execution_engine_version": "1.16.3",
  "module_digest": "sha256-tree-v1:abc",
  "plan": {"resources": 3, "add": 3, "change": 0, "destroy": 0, "read": 0, "no_op": 0},
  "compatibility": {"percentage": 100},
  "cost": {"currency": "USD", "total_monthly": 12.34},
  "warnings": ["heads up"],
  "stages": [{"name": "plan", "status": "passed", "duration_ms": 10, "output": "ok"}],
  "logs": [{"at": "2026-09-18T00:00:01Z", "level": "info", "stage": "plan", "message": "done"}],
  "duration_ms": 42,
  "started_at": "2026-09-18T00:00:00Z",
  "finished_at": "2026-09-18T00:00:01Z"
}`

func TestValidateRegistryHappyPath(t *testing.T) {
	var gotBody ValidateRequest
	var gotAuth, gotWorkspace string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != registryValidationsPath {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		gotWorkspace = r.Header.Get("X-Nimbus-Workspace")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"validation":` + testReport + `}`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "nim_test", "team-a")
	report, raw, err := c.ValidateRegistry(context.Background(), ValidateRequest{
		Namespace: "aws-ia",
		Name:      "label",
		Provider:  "aws",
		Version:   "0.0.6",
		Engine:    "opentofu",
		Variables: map[string]any{"tags": map[string]any{"env": "test"}},
	})
	if err != nil {
		t.Fatalf("ValidateRegistry: %v", err)
	}

	if gotAuth != "Bearer nim_test" {
		t.Fatalf("authorization header = %q", gotAuth)
	}
	if gotWorkspace != "team-a" {
		t.Fatalf("workspace header = %q", gotWorkspace)
	}
	if gotBody.Namespace != "aws-ia" || gotBody.Name != "label" || gotBody.Provider != "aws" ||
		gotBody.Version != "0.0.6" || gotBody.Engine != "opentofu" {
		t.Fatalf("unexpected request body: %+v", gotBody)
	}
	if gotBody.Variables["tags"] == nil {
		t.Fatalf("variables not forwarded: %+v", gotBody.Variables)
	}
	if report.ID != "mkt_test123" || report.Status != "passed" ||
		report.Plan.Add != 3 || report.Compatibility.Percentage != 100 ||
		report.Cost.TotalMonthly != 12.34 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if !strings.Contains(string(raw), `"module_digest"`) {
		t.Fatalf("raw report missing fields: %s", raw)
	}
}

func writeModuleTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"main.tf":            "resource \"aws_s3_bucket\" \"b\" {}",
		".terraform-version": "1.16.3",
		"modules/x/mod.tf":   "output \"x\" {}",
		".terraform/junk.tf": "skip me",
		".git/config":        "skip me",
		"leftover.tfplan":    "skip me",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestValidateLocalHappyPath(t *testing.T) {
	dir := writeModuleTree(t)

	var fields map[string]string
	var tarNames []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != localValidationsPath {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
			t.Fatalf("content type %q: %v", r.Header.Get("Content-Type"), err)
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		fields = map[string]string{}
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("reading multipart: %v", err)
			}
			data, err := io.ReadAll(part)
			if err != nil {
				t.Fatal(err)
			}
			if part.FormName() == "module" {
				gz, err := gzip.NewReader(strings.NewReader(string(data)))
				if err != nil {
					t.Fatalf("gunzip: %v", err)
				}
				tr := tar.NewReader(gz)
				for {
					header, err := tr.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatalf("reading tar: %v", err)
					}
					tarNames = append(tarNames, header.Name)
				}
				continue
			}
			fields[part.FormName()] = string(data)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"validation":` + testReport + `}`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "nim_test", "")
	report, _, err := c.ValidateLocal(context.Background(), dir, ValidateRequest{
		Provider:                 "aws",
		Name:                     "local-module",
		Namespace:                "local",
		Engine:                   "terraform",
		AcknowledgeUntrustedCode: true,
		Variables:                map[string]any{"size": 2},
	})
	if err != nil {
		t.Fatalf("ValidateLocal: %v", err)
	}
	if report.Status != "passed" {
		t.Fatalf("unexpected report: %+v", report)
	}

	if fields["provider"] != "aws" || fields["name"] != "local-module" ||
		fields["namespace"] != "local" || fields["engine"] != "terraform" {
		t.Fatalf("unexpected multipart fields: %+v", fields)
	}
	if fields["acknowledge_untrusted_code"] != "true" {
		t.Fatalf("acknowledge_untrusted_code = %q", fields["acknowledge_untrusted_code"])
	}
	var variables map[string]any
	if err := json.Unmarshal([]byte(fields["variables"]), &variables); err != nil {
		t.Fatalf("variables field is not JSON: %v", err)
	}
	if variables["size"] != float64(2) {
		t.Fatalf("variables = %+v", variables)
	}

	sort.Strings(tarNames)
	want := []string{".terraform-version", "main.tf", "modules/x/mod.tf"}
	if strings.Join(tarNames, ",") != strings.Join(want, ",") {
		t.Fatalf("tar contents = %v, want %v", tarNames, want)
	}
}

func TestErrorMappingTrustAcknowledgement(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{
		  "error": "uncurated module requires explicit trust acknowledgement",
		  "required_field": "acknowledge_untrusted_code",
		  "warnings": ["module publisher is not in the curated catalog"]
		}`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "nim_test", "default")
	_, _, err := c.ValidateRegistry(context.Background(), ValidateRequest{
		RegistryURL: "https://registry.terraform.io/modules/acme/thing/aws/latest",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("error type = %T", err)
	}
	if apiErr.StatusCode != 400 || apiErr.RequiredField != "acknowledge_untrusted_code" {
		t.Fatalf("unexpected APIError: %+v", apiErr)
	}
	text := err.Error()
	for _, want := range []string{
		"uncurated module requires explicit trust acknowledgement",
		"acknowledge_untrusted_code",
		"module publisher is not in the curated catalog",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("error text %q missing %q", text, want)
		}
	}
}

func TestErrorMappingAuthHints(t *testing.T) {
	cases := []struct {
		status int
		hint   string
	}{
		{http.StatusUnauthorized, "NIMBUS_TOKEN"},
		{http.StatusForbidden, "developer role"},
	}
	for _, tc := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"error":"denied"}`))
		}))
		c := NewClient(server.URL, "", "default")
		_, _, err := c.ValidateRegistry(context.Background(), ValidateRequest{
			Namespace: "aws-ia", Name: "label", Provider: "aws",
		})
		server.Close()
		if err == nil {
			t.Fatalf("status %d: expected error", tc.status)
		}
		if !strings.Contains(err.Error(), "denied") || !strings.Contains(err.Error(), tc.hint) {
			t.Fatalf("status %d: error %q missing server message or hint %q", tc.status, err.Error(), tc.hint)
		}
	}
}
