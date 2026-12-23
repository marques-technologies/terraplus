package recipe

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const (
	NamespaceType  = "kubernetes_namespace_v1"
	ConfigMapType  = "kubernetes_config_map_v1"
	DeploymentType = "kubernetes_deployment_v1"
	ServiceType    = "kubernetes_service_v1"
)

const (
	labelNote = "The label (--label) identifies the block inside the module. The name (--name) is the object's name in the cluster."
	nameNote  = "The provider accepts metadata without a name. The recipe asks for an explicit one by terraplus's own choice."
	plainText = "Values are stored in plain text in the code, the state and the cluster. Do not put passwords, tokens or keys here."
	noNsNote  = "Without --namespace-ref, the provider uses the \"default\" namespace."
	container = "spec.template.spec.container."
)

func label() Param {
	return Param{Name: "label", Title: "Block label in the module", Example: "app", Required: true, Check: CheckLabel}
}

func name(example string, check func(string) error) Param {
	return Param{Name: "name", Title: "Name in the cluster", Example: example, Required: true, Doc: "metadata.name", Check: check}
}

func namespaceRef() Param {
	return Param{Name: "namespace-ref", Title: "Namespace declared in the module", Doc: "metadata.namespace", Ref: NamespaceType}
}

// definitions is filled in by init because the summaries read it back.
var definitions []definition

func init() {
	definitions = []definition{
		{
			kind: NamespaceType, file: "namespaces.tf",
			params: []Param{label(), name("custor-dev", checkDNSLabel("namespace"))},
			fields: []string{"metadata.name"},
			notes: []string{
				labelNote,
				"The metadata block is required: terraform validate rejects the resource without it, although the schema does not say so.",
				nameNote,
				"Changing the name after applying makes Terraform replace the namespace. Check the plan first.",
			},
			write: func(f Fixed, b *hclwrite.Body) { metadata(f, b) },
			summary: func(Fixed) []string {
				return []string{"The explicit name is terraplus's choice; the provider does not require it."}
			},
		},
		{
			kind: ConfigMapType, file: "configmaps.tf",
			params: []Param{label(), name("app-config", checkConfigMapName), namespaceRef()},
			fields: []string{"metadata.name", "metadata.namespace", "data"},
			notes:  []string{labelNote, nameNote, plainText},
			write: func(f Fixed, b *hclwrite.Body) {
				metadata(f, b)
				if len(f.Entries) > 0 {
					data := map[string]cty.Value{}
					for _, e := range f.Entries {
						data[e.Key] = cty.StringVal(e.Value)
					}
					b.AppendNewline()
					b.SetAttributeValue("data", cty.MapVal(data))
				}
			},
			summary: func(f Fixed) []string { return append(namespaceSummary(f), plainText) },
		},
		{
			kind: DeploymentType, file: "deployments.tf",
			params: []Param{
				label(), name("custor-api", checkDNSLabel("Deployment")),
				{Name: "image", Title: "Container image", Example: "nginx:1.29", Required: true, Doc: container + "image", Check: checkImage},
				{Name: "replicas", Title: "Replicas", Default: "1", Doc: "spec.replicas", Check: checkNumber("replicas", 0, 1<<31-1)},
				{Name: "container-port", Title: "Container port (empty for none)", Example: "8080", Doc: container + "port.container_port", Check: checkNumber("container-port", 1, 65535)},
				namespaceRef(),
				{Name: "config-ref", Title: "ConfigMap to load as environment variables", Doc: container + "env_from.config_map_ref.name", Ref: ConfigMapType},
			},
			fields: []string{
				"metadata.name", "metadata.namespace", "spec.replicas", "spec.selector.match_labels", "spec.template.metadata.labels",
				container + "name", container + "image", container + "port.container_port", container + "env_from.config_map_ref.name",
			},
			notes: []string{
				labelNote,
				"The recipe labels the pods with app = name and uses the same label in the selector. The API rejects a selector that does not match the pods.",
				"Pods get no resource requests, limits or probes. Add them before using this in production.",
				"By default the provider waits for the rollout, so apply fails if the image cannot start.",
			},
			write: writeDeployment,
			summary: func(f Fixed) []string {
				return append(namespaceSummary(f), "No resource requests, limits or probes are set. Add them before production use.")
			},
		},
		{
			kind: ServiceType, file: "services.tf",
			params: []Param{
				label(), name("custor-api", checkDNSLabel("Service")),
				{Name: "deployment-ref", Title: "Deployment that receives the traffic", Required: true, Doc: "spec.selector", Ref: DeploymentType},
				{Name: "port", Title: "Service port", Default: "80", Doc: "spec.port.port", Check: checkNumber("port", 1, 65535)},
				{Name: "target-port", Title: "Container port (empty for the same as the service)", Example: "8080", Doc: "spec.port.target_port", Check: checkNumber("target-port", 1, 65535)},
				{Name: "service-type", Title: "Type", Default: "ClusterIP", Doc: "spec.type", Options: []string{"ClusterIP", "NodePort", "LoadBalancer"}},
			},
			fields: []string{"metadata.name", "metadata.namespace", "spec.selector", "spec.type", "spec.port.port", "spec.port.target_port"},
			notes: []string{
				labelNote,
				"The selector and the namespace come from the Deployment, so they cannot drift apart.",
				"A LoadBalancer can create a paid resource in a cloud provider.",
			},
			write: writeService,
			summary: func(f Fixed) []string {
				out := []string{fmt.Sprintf("The selector and the namespace come from %s.%s.", DeploymentType, f.get("deployment-ref"))}
				if f.get("service-type") == "LoadBalancer" {
					out = append(out, "A LoadBalancer can create a paid resource in a cloud provider.")
				}
				return out
			},
		},
	}
}

func namespaceSummary(f Fixed) []string {
	if ref := f.get("namespace-ref"); ref != "" {
		return []string{fmt.Sprintf("The namespace comes from %s.%s, so Terraform creates it first.", NamespaceType, ref)}
	}
	return []string{noNsNote}
}

func metadata(f Fixed, b *hclwrite.Body) {
	md := b.AppendNewBlock("metadata", nil).Body()
	md.SetAttributeValue("name", cty.StringVal(f.get("name")))
	if ref := f.get("namespace-ref"); ref != "" {
		md.SetAttributeTraversal("namespace", ref0(NamespaceType, ref, "metadata", "name"))
	}
}

func writeDeployment(f Fixed, b *hclwrite.Body) {
	app := cty.ObjectVal(map[string]cty.Value{"app": cty.StringVal(f.get("name"))})
	block := func(b *hclwrite.Body, name string) *hclwrite.Body {
		if len(b.Attributes())+len(b.Blocks()) > 0 {
			b.AppendNewline()
		}
		return b.AppendNewBlock(name, nil).Body()
	}
	metadata(f, b)
	spec := block(b, "spec")
	spec.SetAttributeValue("replicas", cty.NumberIntVal(f.number("replicas")))
	block(spec, "selector").SetAttributeValue("match_labels", app)
	template := block(spec, "template")
	block(template, "metadata").SetAttributeValue("labels", app)
	c := block(block(template, "spec"), "container")
	c.SetAttributeValue("name", cty.StringVal(f.get("name")))
	c.SetAttributeValue("image", cty.StringVal(f.get("image")))
	if f.get("container-port") != "" {
		block(c, "port").SetAttributeValue("container_port", cty.NumberIntVal(f.number("container-port")))
	}
	if ref := f.get("config-ref"); ref != "" {
		block(block(c, "env_from"), "config_map_ref").SetAttributeTraversal("name", ref0(ConfigMapType, ref, "metadata", "name"))
	}
}

func writeService(f Fixed, b *hclwrite.Body) {
	ref := f.get("deployment-ref")
	md := b.AppendNewBlock("metadata", nil).Body()
	md.SetAttributeValue("name", cty.StringVal(f.get("name")))
	md.SetAttributeTraversal("namespace", ref0(DeploymentType, ref, "metadata", "namespace"))
	b.AppendNewline()
	spec := b.AppendNewBlock("spec", nil).Body()
	spec.SetAttributeValue("type", cty.StringVal(f.get("service-type")))
	spec.SetAttributeTraversal("selector", ref0(DeploymentType, ref, "spec", "selector", "match_labels"))
	spec.AppendNewline()
	port := spec.AppendNewBlock("port", nil).Body()
	port.SetAttributeValue("port", cty.NumberIntVal(f.number("port")))
	target := f.number("target-port")
	if target == 0 {
		target = f.number("port")
	}
	port.SetAttributeValue("target_port", cty.NumberIntVal(target))
}

// ref0 refers to a field through the first instance of each block on the way.
func ref0(typ, label string, path ...string) hcl.Traversal {
	t := hcl.Traversal{hcl.TraverseRoot{Name: typ}, hcl.TraverseAttr{Name: label}}
	for i, p := range path {
		t = append(t, hcl.TraverseAttr{Name: p})
		if i < len(path)-1 {
			t = append(t, hcl.TraverseIndex{Key: cty.NumberIntVal(0)})
		}
	}
	return t
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func checkDNSLabel(what string) func(string) error {
	return func(s string) error {
		if len(s) > 63 || !dnsLabel.MatchString(s) {
			return exit.Usagef("invalid %s name %q: use up to 63 lowercase letters, digits and -, starting and ending with a letter or digit", what, s)
		}
		if what == "Service" && unicode.IsDigit(rune(s[0])) {
			return exit.Usagef("invalid Service name %q: it cannot start with a digit", s)
		}
		return nil
	}
}

func checkConfigMapName(s string) error {
	ok := len(s) <= 253
	for part := range strings.SplitSeq(s, ".") {
		ok = ok && dnsLabel.MatchString(part)
	}
	if !ok {
		return exit.Usagef("invalid ConfigMap name %q: use up to 253 lowercase letters, digits, - and ., with each part starting and ending with a letter or digit", s)
	}
	return nil
}

func checkImage(s string) error {
	if s == "" || !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return exit.Usagef("invalid image %q: use a reference such as nginx:1.29", s)
	}
	return nil
}

func checkNumber(name string, lo, hi int64) func(string) error {
	return func(s string) error {
		if n, err := strconv.ParseInt(s, 10, 64); err != nil || n < lo || n > hi {
			return exit.Usagef("invalid %s %q: use a number from %d to %d", name, s, lo, hi)
		}
		return nil
	}
}
