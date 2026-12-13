package config

import (
	"bytes"
	"io"
	"os/exec"
	"path/filepath"
	"testing"

	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/yaml"
)

func TestHelmConsolePodSelectors(t *testing.T) {
	root := filepath.Join("..", "..")
	requireChartDependencies(t, root)
	for _, enabled := range []string{"true", "false"} {
		t.Run("chartmuseum="+enabled, func(t *testing.T) {
			cmd := exec.Command("helm", "template", "test", filepath.Join(root, "helm", "console"),
				"--set", "replicaCount=2", "--set", "chartmuseum.enabled="+enabled)
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}

			pods := map[string]labels.Set{}
			selectors := map[string]labels.Set{}
			decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(out), 4096)
			for {
				var object struct {
					Kind     string
					Metadata struct{ Name string }
					Spec     struct {
						Selector map[string]any
						Template struct {
							Metadata struct{ Labels labels.Set }
							Spec     struct {
								TopologySpreadConstraints []struct {
									LabelSelector struct{ MatchLabels labels.Set }
								}
							}
						}
					}
				}
				if err := decoder.Decode(&object); err == io.EOF {
					break
				} else if err != nil {
					t.Fatal(err)
				}
				name := object.Metadata.Name
				switch object.Kind {
				case "Deployment":
					pods[name] = object.Spec.Template.Metadata.Labels
					if name == "test-console" {
						selectors["spread"] = object.Spec.Template.Spec.TopologySpreadConstraints[0].LabelSelector.MatchLabels
					}
				case "Service", "PodDisruptionBudget":
					selector := object.Spec.Selector
					if object.Kind == "PodDisruptionBudget" {
						selector = selector["matchLabels"].(map[string]any)
						name = "pdb"
					}
					selectors[name] = labels.Set{}
					for key, value := range selector {
						selectors[name][key] = value.(string)
					}
				}
			}

			_, installed := pods["test-console-chartmuseum"]
			if installed != (enabled == "true") || pods["test-console"] == nil {
				t.Fatalf("unexpected pod templates: %v", pods)
			}
			want := map[string]string{"test-console": "test-console", "test-console-metrics": "test-console", "pdb": "test-console", "spread": "test-console"}
			if installed {
				want["test-console-chartmuseum"] = "test-console-chartmuseum"
			}
			for name, target := range want {
				if len(selectors[name]) == 0 {
					t.Fatalf("missing selector for %s", name)
				}
				for deployment, pod := range pods {
					if selectors[name].AsSelector().Matches(pod) != (deployment == target) {
						t.Errorf("%s should select only %s, mismatch on %s", name, target, deployment)
					}
				}
			}
		})
	}
}
