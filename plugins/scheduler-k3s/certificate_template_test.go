package scheduler_k3s

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
)

func renderCertificateTemplate(t *testing.T, values map[string]interface{}) []map[string]interface{} {
	t.Helper()

	chartDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(chartDir, "templates"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	chartYAML := []byte("apiVersion: v2\nname: test\nversion: 0.0.1\n")
	if err := os.WriteFile(filepath.Join(chartDir, "Chart.yaml"), chartYAML, 0o644); err != nil {
		t.Fatalf("write Chart.yaml: %v", err)
	}

	certificateTpl, err := templates.ReadFile("templates/chart/certificate.yaml")
	if err != nil {
		t.Fatalf("read certificate template: %v", err)
	}
	if err := os.WriteFile(filepath.Join(chartDir, "templates", "certificate.yaml"), certificateTpl, 0o644); err != nil {
		t.Fatalf("write certificate template: %v", err)
	}

	helpersTpl, err := templates.ReadFile("templates/chart/_helpers.tpl")
	if err != nil {
		t.Fatalf("read _helpers: %v", err)
	}
	if err := os.WriteFile(filepath.Join(chartDir, "templates", "_helpers.tpl"), helpersTpl, 0o644); err != nil {
		t.Fatalf("write _helpers: %v", err)
	}

	loaded, err := loader.Load(chartDir)
	if err != nil {
		t.Fatalf("load chart: %v", err)
	}

	renderValues, err := chartutil.ToRenderValues(loaded, values, chartutil.ReleaseOptions{Name: "test", Namespace: "default"}, nil)
	if err != nil {
		t.Fatalf("ToRenderValues: %v", err)
	}

	rendered, err := engine.Render(loaded, renderValues)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	manifest, ok := rendered["test/templates/certificate.yaml"]
	if !ok {
		t.Fatalf("certificate.yaml not rendered; got: %v", rendered)
	}

	var docs []map[string]interface{}
	decoder := yaml.NewDecoder(strings.NewReader(manifest))
	for {
		var doc map[string]interface{}
		if err := decoder.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("yaml decode failed: %v\nrendered:\n%s", err, manifest)
		}
		if doc != nil {
			docs = append(docs, doc)
		}
	}

	return docs
}

func testCertificateValues(tlsEnabled, useImportedCert bool, issuerName string) map[string]interface{} {
	web := map[string]interface{}{
		"domains": []interface{}{
			map[string]interface{}{"name": "app.example.com"},
		},
		"tls": map[string]interface{}{
			"enabled":           tlsEnabled,
			"issuer_name":       issuerName,
			"use_imported_cert": useImportedCert,
		},
	}

	return map[string]interface{}{
		"global": map[string]interface{}{
			"app_name":  "myapp",
			"namespace": "myns",
		},
		"processes": map[string]interface{}{
			"web": map[string]interface{}{
				"web": web,
			},
		},
	}
}

func TestCertificateTemplateUsesCustomIssuerName(t *testing.T) {
	docs := renderCertificateTemplate(t, testCertificateValues(true, false, "acmedns"))
	if len(docs) != 1 {
		t.Fatalf("expected 1 certificate, got %d", len(docs))
	}

	doc := findDocByName(t, docs, "myapp-web")
	if doc["kind"] != "Certificate" {
		t.Fatalf("expected kind Certificate, got %#v", doc["kind"])
	}

	spec, ok := doc["spec"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected certificate spec map, got %#v", doc["spec"])
	}

	issuerRef, ok := spec["issuerRef"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected issuerRef map, got %#v", spec["issuerRef"])
	}
	if issuerRef["kind"] != "ClusterIssuer" {
		t.Fatalf("expected issuerRef kind %q, got %#v", "ClusterIssuer", issuerRef["kind"])
	}
	if issuerRef["name"] != "acmedns" {
		t.Fatalf("expected custom issuer name %q, got %#v", "acmedns", issuerRef["name"])
	}
}
