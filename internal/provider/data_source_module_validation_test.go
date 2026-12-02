package provider

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nimbus-all-cloud/provider/internal/client"
)

func nullModel() *moduleValidationModel {
	return &moduleValidationModel{
		RegistryURL:              types.StringNull(),
		Namespace:                types.StringNull(),
		Name:                     types.StringNull(),
		Provider:                 types.StringNull(),
		Version:                  types.StringNull(),
		LocalPath:                types.StringNull(),
		Engine:                   types.StringNull(),
		VariablesJSON:            types.StringNull(),
		AcknowledgeUntrustedCode: types.BoolNull(),
		Warnings:                 types.ListNull(types.StringType),
	}
}

func diagTexts(m *moduleValidationModel) []string {
	diags := validateModelConfig(m)
	texts := make([]string, 0, len(diags))
	for _, d := range diags {
		texts = append(texts, d.Summary()+": "+d.Detail())
	}
	return texts
}

func anyContains(texts []string, want string) bool {
	for _, text := range texts {
		if strings.Contains(text, want) {
			return true
		}
	}
	return false
}

func TestValidateModelConfig(t *testing.T) {
	cases := []struct {
		name      string
		mutate    func(*moduleValidationModel)
		wantError string
	}{
		{
			name: "registry selector complete",
			mutate: func(m *moduleValidationModel) {
				m.Namespace = types.StringValue("aws-ia")
				m.Name = types.StringValue("label")
				m.Provider = types.StringValue("aws")
				m.Version = types.StringValue("0.0.6")
			},
		},
		{
			name: "namespace without name and provider",
			mutate: func(m *moduleValidationModel) {
				m.Namespace = types.StringValue("aws-ia")
			},
			wantError: "must be set together",
		},
		{
			name: "name without namespace",
			mutate: func(m *moduleValidationModel) {
				m.Name = types.StringValue("label")
			},
			wantError: "requires namespace and cloud_provider",
		},
		{
			name: "version without namespace",
			mutate: func(m *moduleValidationModel) {
				m.RegistryURL = types.StringValue("https://registry.terraform.io/modules/aws-ia/label/aws/latest")
				m.Version = types.StringValue("0.0.6")
			},
			wantError: "only valid together with namespace",
		},
		{
			name: "local path with acknowledgement",
			mutate: func(m *moduleValidationModel) {
				m.LocalPath = types.StringValue("./module")
				m.Provider = types.StringValue("aws")
				m.AcknowledgeUntrustedCode = types.BoolValue(true)
			},
		},
		{
			name: "local path without acknowledgement",
			mutate: func(m *moduleValidationModel) {
				m.LocalPath = types.StringValue("./module")
				m.Provider = types.StringValue("aws")
			},
			wantError: "acknowledge_untrusted_code = true",
		},
		{
			name: "local path with acknowledgement false",
			mutate: func(m *moduleValidationModel) {
				m.LocalPath = types.StringValue("./module")
				m.Provider = types.StringValue("aws")
				m.AcknowledgeUntrustedCode = types.BoolValue(false)
			},
			wantError: "acknowledge_untrusted_code = true",
		},
		{
			name: "local path without provider",
			mutate: func(m *moduleValidationModel) {
				m.LocalPath = types.StringValue("./module")
				m.AcknowledgeUntrustedCode = types.BoolValue(true)
			},
			wantError: "provider attribute",
		},
		{
			name: "registry url with variables",
			mutate: func(m *moduleValidationModel) {
				m.RegistryURL = types.StringValue("https://registry.terraform.io/modules/aws-ia/label/aws/latest")
				m.VariablesJSON = types.StringValue(`{"tags":{"env":"test"}}`)
			},
		},
		{
			name: "invalid variables json",
			mutate: func(m *moduleValidationModel) {
				m.RegistryURL = types.StringValue("https://registry.terraform.io/modules/aws-ia/label/aws/latest")
				m.VariablesJSON = types.StringValue(`{not json`)
			},
			wantError: "must be a JSON object",
		},
		{
			name: "non-object variables json",
			mutate: func(m *moduleValidationModel) {
				m.RegistryURL = types.StringValue("https://registry.terraform.io/modules/aws-ia/label/aws/latest")
				m.VariablesJSON = types.StringValue(`["a","b"]`)
			},
			wantError: "must be a JSON object",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := nullModel()
			tc.mutate(m)
			texts := diagTexts(m)
			if tc.wantError == "" {
				if len(texts) != 0 {
					t.Fatalf("expected no diagnostics, got %v", texts)
				}
				return
			}
			if !anyContains(texts, tc.wantError) {
				t.Fatalf("expected diagnostic containing %q, got %v", tc.wantError, texts)
			}
		})
	}
}

func TestValidateModelConfigSkipsUnknown(t *testing.T) {
	m := nullModel()
	m.LocalPath = types.StringValue("./module")
	m.Provider = types.StringValue("aws")
	m.AcknowledgeUntrustedCode = types.BoolUnknown()
	m.VariablesJSON = types.StringUnknown()
	if texts := diagTexts(m); len(texts) != 0 {
		t.Fatalf("expected no diagnostics for unknown values, got %v", texts)
	}
}

func TestFirstFailureDetail(t *testing.T) {
	report := &client.ValidationReport{
		Stages: []client.Stage{
			{Name: "init", Status: "passed"},
			{Name: "plan", Status: "failed", Output: "boom"},
		},
	}
	got := firstFailureDetail(report)
	if !strings.Contains(got, `"plan"`) || !strings.Contains(got, "boom") {
		t.Fatalf("unexpected detail %q", got)
	}

	report.Stages = nil
	report.Logs = []client.LogEntry{{Message: "line one"}, {Message: "line two"}}
	if got := firstFailureDetail(report); !strings.Contains(got, "line two") {
		t.Fatalf("unexpected log fallback %q", got)
	}
}
