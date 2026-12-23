package lookup

import (
	"fmt"
	"io"
	"sort"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terra-plus/terraplus/internal/build"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/module"
	"github.com/terra-plus/terraplus/internal/recipe"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/text"
)

// Explain prints the fields of a type, or of the blocks at path inside it. Without data,
// it prefers the resource and falls back to the data source. It reports whether a data
// source with the same name was left out.
func Explain(w io.Writer, ix *schema.Index, typ, path string, data bool) (bool, error) {
	kind, other := schema.Managed, schema.Data
	if data {
		kind, other = other, kind
	}
	found, others := ix.Find(typ, kind), ix.Find(typ, other)
	if len(found) == 0 && !data {
		found, others = others, nil // the type only exists as a data source
	}
	if len(found) == 0 {
		return false, exit.Usagef("%s does not exist as a %s in this module's providers. Try terraplus search.", typ, kind)
	}
	for _, e := range found {
		if err := explain(w, e, path); err != nil {
			return false, err
		}
	}
	return len(others) > 0 && !data, nil
}

// explain prints a block and opens one level of nested blocks. Deeper ones stay
// reachable by path, so they do not bury the decisions that matter.
func explain(w io.Writer, e schema.Entry, path string) error {
	block, desc := e.Block, e.Block.Description
	if path != "" {
		for _, step := range strings.Split(path, ".") {
			nb := block.NestedBlocks[step]
			if nb == nil || nb.Block == nil {
				return exit.Usagef("%s has no block %q in %q. Blocks available at that level: %s",
					e.Type, step, path, orNone(names(block.NestedBlocks)))
			}
			block, desc = nb.Block, nb.Block.Description
		}
	}

	title := e.Type
	if path != "" {
		title += " › " + path
	}
	fmt.Fprintf(w, "%s\n%s · %s %s\n", title, e.Kind, module.ShortSource(e.Source), e.Version)
	if e.Block.Deprecated {
		fmt.Fprintln(w, "DEPRECATED by the provider")
	}
	fmt.Fprintf(w, "\n%s\n", text.Describe(desc))

	if path == "" && e.Kind == schema.Managed && e.Source == module.KubernetesSource {
		if notes := recipe.Notes(e.Type); len(notes) > 0 {
			fmt.Fprintln(w, "\nTERRAPLUS NOTES (editorial, not from the provider)")
			for _, n := range notes {
				fmt.Fprintf(w, "  - %s\n", n)
			}
		}
	}
	fmt.Fprintln(w, "\nPROVIDER SCHEMA (may omit rules between fields and API requirements)")
	printFields(w, block.Attributes, block.NestedBlocks, path, "  ", true)
	return nil
}

func printFields(w io.Writer, attrs map[string]*tfjson.SchemaAttribute, blocks map[string]*tfjson.SchemaBlockType, path, indent string, expand bool) {
	var required, optional, computed []string
	for name, a := range attrs {
		switch {
		case a.Required:
			required = append(required, name)
		case a.Optional:
			optional = append(optional, name)
		default:
			computed = append(computed, name)
		}
	}
	var requiredBlocks, optionalBlocks []string
	for name, nb := range blocks {
		if nb.MinItems > 0 {
			requiredBlocks = append(requiredBlocks, name)
		} else {
			optionalBlocks = append(optionalBlocks, name)
		}
	}
	if len(attrs)+len(blocks) == 0 {
		fmt.Fprintf(w, "%s(no fields)\n", indent)
		return
	}

	section := func(title string, attrNames, blockNames []string) {
		if len(attrNames)+len(blockNames) == 0 {
			return
		}
		sort.Strings(attrNames)
		sort.Strings(blockNames)
		fmt.Fprintf(w, "%s%s\n", indent, title)
		for _, n := range attrNames {
			printAttribute(w, n, attrs[n], indent+"  ")
		}
		for _, n := range blockNames {
			printNested(w, n, blocks[n], path, indent+"  ", expand)
		}
	}
	section("Required", required, requiredBlocks)
	section("Optional according to the schema", optional, optionalBlocks)
	section("Computed only (not configurable)", computed, nil)
}

func printAttribute(w io.Writer, name string, a *tfjson.SchemaAttribute, indent string) {
	var marks []string
	if a.Optional && a.Computed {
		marks = append(marks, "computed if omitted")
	}
	if a.Sensitive {
		marks = append(marks, "sensitive")
	}
	if a.WriteOnly {
		marks = append(marks, "write-only")
	}
	if a.Deprecated {
		marks = append(marks, "deprecated")
	}
	suffix := ""
	if len(marks) > 0 {
		suffix = " [" + strings.Join(marks, ", ") + "]"
	}
	fmt.Fprintf(w, "%s%s: %s%s\n", indent, name, build.TypeOf(a), suffix)
	fmt.Fprintf(w, "%s    %s\n", indent, text.Describe(a.Description))
	if a.AttributeNestedType != nil {
		printFields(w, a.AttributeNestedType.Attributes, nil, "", indent+"    ", false)
	}
}

func printNested(w io.Writer, name string, nb *tfjson.SchemaBlockType, path, indent string, expand bool) {
	full := name
	if path != "" {
		full = path + "." + name
	}
	fmt.Fprintf(w, "%s%s { } block, %s\n", indent, name, cardinality(nb))
	if nb.Block == nil {
		return
	}
	fmt.Fprintf(w, "%s    %s\n", indent, text.Describe(nb.Block.Description))
	if expand {
		printFields(w, nb.Block.Attributes, nb.Block.NestedBlocks, full, indent+"    ", false)
		return
	}
	fmt.Fprintf(w, "%s    To open it, add the path: %s\n", indent, full)
}

func cardinality(nb *tfjson.SchemaBlockType) string {
	switch {
	case nb.NestingMode == tfjson.SchemaNestingModeSingle || nb.NestingMode == tfjson.SchemaNestingModeGroup:
		return "at most 1"
	case nb.MinItems > 0 && nb.MinItems == nb.MaxItems:
		return fmt.Sprintf("exactly %d", nb.MinItems)
	case nb.MinItems > 0 && nb.MaxItems > 0:
		return fmt.Sprintf("%d to %d", nb.MinItems, nb.MaxItems)
	case nb.MinItems > 0:
		return fmt.Sprintf("at least %d", nb.MinItems)
	case nb.MaxItems > 0:
		return fmt.Sprintf("at most %d", nb.MaxItems)
	}
	return "count not stated in the schema"
}

func names(m map[string]*tfjson.SchemaBlockType) string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
