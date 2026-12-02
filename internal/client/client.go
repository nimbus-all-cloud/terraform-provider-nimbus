package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	registryValidationsPath = "/api/v1/marketplace/validations"
	localValidationsPath    = "/api/v1/marketplace/validations/local"
)

// Client is a typed HTTP client for the Nimbus Module Marketplace API.
type Client struct {
	baseURL    string
	token      string
	workspace  string
	httpClient *http.Client
}

// NewClient builds a Client. baseURL must not contain a trailing path; a
// trailing slash is trimmed. workspace defaults to "default" when empty.
func NewClient(baseURL, token, workspace string) *Client {
	if workspace == "" {
		workspace = "default"
	}
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		token:     token,
		workspace: workspace,
		// Marketplace validations are synchronous and can take up to 15
		// minutes server-side.
		httpClient: &http.Client{Timeout: 16 * time.Minute},
	}
}

// ValidateRequest is the JSON body of POST /api/v1/marketplace/validations.
// Exactly one module selector applies: Namespace+Name+Provider (+optional
// Version) or RegistryURL.
type ValidateRequest struct {
	Namespace                string         `json:"namespace,omitempty"`
	Name                     string         `json:"name,omitempty"`
	Provider                 string         `json:"provider,omitempty"`
	Version                  string         `json:"version,omitempty"`
	RegistryURL              string         `json:"registry_url,omitempty"`
	AcknowledgeUntrustedCode bool           `json:"acknowledge_untrusted_code,omitempty"`
	Engine                   string         `json:"engine,omitempty"`
	Variables                map[string]any `json:"variables,omitempty"`
}

// PlanSummary mirrors the plan section of a validation report.
type PlanSummary struct {
	Resources int64 `json:"resources"`
	Add       int64 `json:"add"`
	Change    int64 `json:"change"`
	Destroy   int64 `json:"destroy"`
	Read      int64 `json:"read"`
	NoOp      int64 `json:"no_op"`
}

// Compatibility mirrors the compatibility section of a validation report.
type Compatibility struct {
	Percentage float64 `json:"percentage"`
}

// Cost mirrors the cost section of a validation report.
type Cost struct {
	Currency     string  `json:"currency"`
	TotalMonthly float64 `json:"total_monthly"`
}

// Stage is one automated step of a validation run.
type Stage struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms"`
	Output     string `json:"output"`
}

// LogEntry is one structured log line of a validation run.
type LogEntry struct {
	At      string `json:"at"`
	Level   string `json:"level"`
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

// ValidationReport is the report returned inside {"validation": ...}.
type ValidationReport struct {
	ID                     string        `json:"id"`
	Status                 string        `json:"status"`
	ExecutionEngine        string        `json:"execution_engine"`
	ExecutionEngineVersion string        `json:"execution_engine_version"`
	ModuleDigest           string        `json:"module_digest"`
	Plan                   PlanSummary   `json:"plan"`
	Compatibility          Compatibility `json:"compatibility"`
	Cost                   Cost          `json:"cost"`
	Warnings               []string      `json:"warnings"`
	Stages                 []Stage       `json:"stages"`
	Logs                   []LogEntry    `json:"logs"`
	DurationMS             int64         `json:"duration_ms"`
	StartedAt              string        `json:"started_at"`
	FinishedAt             string        `json:"finished_at"`
}

type validationResponse struct {
	Validation json.RawMessage `json:"validation"`
}

// APIError is a non-2xx response from the Nimbus API. Message, RequiredField,
// and Warnings are surfaced verbatim from the server error body.
type APIError struct {
	StatusCode    int
	Message       string
	RequiredField string
	Warnings      []string
}

type errorResponse struct {
	Error         string   `json:"error"`
	RequiredField string   `json:"required_field"`
	Warnings      []string `json:"warnings"`
}

// Error renders the server error with a status-specific hint.
func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "nimbus API returned %d", e.StatusCode)
	if e.Message != "" {
		fmt.Fprintf(&b, ": %s", e.Message)
	}
	if e.RequiredField != "" {
		fmt.Fprintf(&b, " (required_field: %s)", e.RequiredField)
	}
	for _, w := range e.Warnings {
		fmt.Fprintf(&b, "\nwarning: %s", w)
	}
	switch e.StatusCode {
	case http.StatusUnauthorized:
		b.WriteString("\nhint: authentication is enabled on this Nimbus server; set the provider token attribute or NIMBUS_TOKEN to a nim_... API token")
	case http.StatusForbidden:
		b.WriteString("\nhint: marketplace validations require a token with the developer role in the target workspace; check the workspace attribute or NIMBUS_WORKSPACE")
	case http.StatusNotFound:
		b.WriteString("\nhint: the module or endpoint was not found; verify the module selector and that the Nimbus server exposes the marketplace API")
	case http.StatusRequestEntityTooLarge:
		b.WriteString("\nhint: the uploaded module archive exceeds the server limits (8 MiB compressed, 512 files, 4 MiB per file)")
	case http.StatusBadGateway:
		b.WriteString("\nhint: the Nimbus server could not reach an upstream dependency (for example the public Terraform Registry); retry later or check server logs")
	}
	return b.String()
}

func decodeError(status int, body []byte) *APIError {
	apiErr := &APIError{StatusCode: status}
	var parsed errorResponse
	if err := json.Unmarshal(body, &parsed); err == nil {
		apiErr.Message = parsed.Error
		apiErr.RequiredField = parsed.RequiredField
		apiErr.Warnings = parsed.Warnings
	}
	return apiErr
}

func (c *Client) doRequest(ctx context.Context, method, path, contentType string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("X-Nimbus-Workspace", c.workspace)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, decodeError(resp.StatusCode, respBody)
	}
	return respBody, nil
}

func decodeValidation(body []byte) (*ValidationReport, []byte, error) {
	var envelope validationResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, nil, fmt.Errorf("decoding validation response: %w", err)
	}
	if len(envelope.Validation) == 0 {
		return nil, nil, fmt.Errorf("validation response did not contain a report")
	}
	var report ValidationReport
	if err := json.Unmarshal(envelope.Validation, &report); err != nil {
		return nil, nil, fmt.Errorf("decoding validation report: %w", err)
	}
	return &report, envelope.Validation, nil
}

// ValidateRegistry runs a synchronous validation for a registry module.
// It returns the decoded report plus its raw JSON.
func (c *Client) ValidateRegistry(ctx context.Context, req ValidateRequest) (*ValidationReport, []byte, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	body, err := c.doRequest(ctx, http.MethodPost, registryValidationsPath, "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	return decodeValidation(body)
}

// skippedDirNames are directory names excluded from local module uploads.
var skippedDirNames = map[string]bool{
	".terraform": true,
	".git":       true,
}

// BuildModuleArchive writes a gzipped tar of dir containing regular files
// only. Dotfiles such as .terraform-version are included; .terraform/ and
// .git/ directories and *.tfplan leftovers are skipped. Server-side caps
// (8 MiB compressed, 512 files, 4 MiB per file) are enforced by Nimbus.
func BuildModuleArchive(dir string, w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)

	root := filepath.Clean(dir)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if skippedDirNames[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".tfplan") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		tw.Close()
		gz.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		gz.Close()
		return err
	}
	return gz.Close()
}

// ValidateLocal uploads the module rooted at dir as a tar.gz archive and runs
// a synchronous validation. It returns the decoded report plus its raw JSON.
func (c *Client) ValidateLocal(ctx context.Context, dir string, req ValidateRequest) (*ValidationReport, []byte, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	fileWriter, err := mw.CreateFormFile("module", "module.tar.gz")
	if err != nil {
		return nil, nil, err
	}
	if err := BuildModuleArchive(dir, fileWriter); err != nil {
		return nil, nil, fmt.Errorf("building module archive: %w", err)
	}

	fields := map[string]string{
		"provider":                   req.Provider,
		"name":                       req.Name,
		"namespace":                  req.Namespace,
		"engine":                     req.Engine,
		"acknowledge_untrusted_code": "true",
	}
	if req.Variables != nil {
		variables, err := json.Marshal(req.Variables)
		if err != nil {
			return nil, nil, err
		}
		fields["variables"] = string(variables)
	}
	for key, value := range fields {
		if value == "" {
			continue
		}
		if err := mw.WriteField(key, value); err != nil {
			return nil, nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, nil, err
	}

	body, err := c.doRequest(ctx, http.MethodPost, localValidationsPath, mw.FormDataContentType(), &buf)
	if err != nil {
		return nil, nil, err
	}
	return decodeValidation(body)
}
