// Package build generates HCL for any block described by a provider schema.
//
// The schema gives the structure: which fields exist, their types, which are
// required. It can omit rules between fields, so terraform validate is still needed.
package build

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// Setting gives a value to a field. Path goes through blocks and nested objects with
// dots, picks a repeated one with [n], and ends in a key for maps, such as
// "tags.Env" or "ingress[1].from_port".
type Setting struct {
	Path  string
	Value string
	// Expr means Value is an HCL expression, such as aws_vpc.main.id. Otherwise it is
	// data: text for string fields and a literal for the other types.
	Expr bool
}

// Parse reads PATH=VALUE.
func Parse(s string, expr bool) (Setting, error) {
	path, value, ok := strings.Cut(s, "=")
	if !ok || path == "" {
		return Setting{}, exit.Usagef("invalid setting %q: use FIELD=VALUE", s)
	}
	return Setting{path, value, expr}, nil
}

// ParseAll reads the values of --set and --expr, in that order.
func ParseAll(set, expr []string) ([]Setting, error) {
	var out []Setting
	for i, v := range slices.Concat(set, expr) {
		s, err := Parse(v, i >= len(set))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// Check validates one setting on its own, ignoring what else is missing.
func Check(b *tfjson.SchemaBlock, s Setting) error {
	return newObject(b).set(s.Path, s.Path, s)
}

// Missing lists the required fields that the settings leave out.
func Missing(b *tfjson.SchemaBlock, settings []Setting) ([]string, error) {
	o, err := fill(b, settings)
	if err != nil {
		return nil, err
	}
	return o.missing(""), nil
}

// Write adds the settings to body.
func Write(body *hclwrite.Body, b *tfjson.SchemaBlock, settings []Setting) error {
	o, err := fill(b, settings)
	if err != nil {
		return err
	}
	if missing := o.missing(""); len(missing) > 0 {
		return exit.Usagef("missing required fields: %s.\nGive each one with --set FIELD=VALUE or --expr FIELD=EXPRESSION", strings.Join(missing, ", "))
	}
	o.write(body)
	return nil
}

// NullNote names the attributes that Write fills with null, or is empty. Terraform needs
// every attribute of an object, and the schema does not say which ones can be left out.
func NullNote(b *tfjson.SchemaBlock, settings []Setting) string {
	o, err := fill(b, settings)
	if err != nil {
		return ""
	}
	names := o.nullNames("")
	if len(names) == 0 {
		return ""
	}
	slices.Sort(names)
	return "Filled with null, because Terraform needs every attribute of these objects: " +
		strings.Join(slices.Compact(names), ", ") + ". Check whether you need any of them."
}

func fill(b *tfjson.SchemaBlock, settings []Setting) (*object, error) {
	o := newObject(b)
	for _, s := range settings {
		if err := o.set(s.Path, s.Path, s); err != nil {
			return nil, err
		}
	}
	return o, o.checkCounts("")
}

// object is a block or a nested attribute being filled in.
type object struct {
	attrs    map[string]*tfjson.SchemaAttribute
	blocks   map[string]*tfjson.SchemaBlockType
	values   map[string]hclwrite.Tokens
	keys     map[string]map[string]hclwrite.Tokens // maps given key by key
	children map[string]map[int]*object            // blocks and nested attributes
	complete bool                                  // needs every attribute, with null for the ones not given
	nulls    []string                              // attributes filled with null inside whole values
}

func newObject(b *tfjson.SchemaBlock) *object {
	if b == nil {
		b = &tfjson.SchemaBlock{}
	}
	return &object{
		attrs: b.Attributes, blocks: b.NestedBlocks,
		values:   map[string]hclwrite.Tokens{},
		keys:     map[string]map[string]hclwrite.Tokens{},
		children: map[string]map[int]*object{},
	}
}

func newNested(t *tfjson.SchemaNestedAttributeType) *object {
	return newObject(&tfjson.SchemaBlock{Attributes: t.Attributes})
}

// nested describes an attribute that holds objects, or is nil. Older providers declare
// objects only as a type, which does not say what is required.
func nested(a *tfjson.SchemaAttribute) (t *tfjson.SchemaNestedAttributeType, complete bool) {
	if a.AttributeNestedType != nil {
		return a.AttributeNestedType, false
	}
	typ, mode := a.AttributeType, tfjson.SchemaNestingModeSingle
	switch {
	case typ.IsListType():
		typ, mode = typ.ElementType(), tfjson.SchemaNestingModeList
	case typ.IsSetType():
		typ, mode = typ.ElementType(), tfjson.SchemaNestingModeSet
	}
	if !typ.IsObjectType() {
		return nil, false
	}
	t = &tfjson.SchemaNestedAttributeType{NestingMode: mode, Attributes: map[string]*tfjson.SchemaAttribute{}}
	for name, at := range typ.AttributeTypes() {
		t.Attributes[name] = &tfjson.SchemaAttribute{AttributeType: at, Optional: true, Sensitive: a.Sensitive}
	}
	return t, true
}

func (o *object) child(name string, index int, make func() *object) *object {
	if o.children[name] == nil {
		o.children[name] = map[int]*object{}
	}
	if o.children[name][index] == nil {
		o.children[name][index] = make()
	}
	return o.children[name][index]
}

// step splits "name[2].rest". The index is -1 when absent.
func step(path string) (name string, index int, rest string, err error) {
	end := strings.IndexAny(path, ".[")
	if end < 0 {
		return path, -1, "", nil
	}
	name, rest, index = path[:end], path[end:], -1
	if rest[0] == '[' {
		number, after, ok := strings.Cut(rest[1:], "]")
		n, convErr := strconv.Atoi(number)
		if !ok || convErr != nil || n < 0 || (after != "" && after[0] != '.') {
			return "", 0, "", exit.Usagef("invalid index in %q: use name[0], name[1]", path)
		}
		index, rest = n, after
	}
	return name, index, strings.TrimPrefix(rest, "."), nil
}

func (o *object) set(full, path string, s Setting) error {
	name, index, rest, err := step(path)
	if err != nil {
		return err
	}
	if a := o.attrs[name]; a != nil {
		return o.setAttribute(full, name, index, rest, a, s)
	}
	nb := o.blocks[name]
	if nb == nil {
		return exit.Usagef("field %q does not exist: there is no %q. Available at that level: %s", full, name, strings.Join(o.names(), ", "))
	}
	if nb.NestingMode == tfjson.SchemaNestingModeMap {
		return exit.Usagef("%q: blocks with labels are not supported yet", full)
	}
	c := o.child(name, max(index, 0), func() *object { return newObject(nb.Block) })
	if rest != "" {
		return c.set(full, rest, s)
	}
	if strings.TrimSpace(s.Value) != "{}" {
		return exit.Usagef("%q is a block: set one of its fields, such as %s.%s, or use {} for an empty block", full, full, cmp.Or(first(c.names()), "field"))
	}
	return nil
}

func (o *object) setAttribute(full, name string, index int, rest string, a *tfjson.SchemaAttribute, s Setting) error {
	if !a.Required && !a.Optional {
		return exit.Usagef("%q is computed by the provider and cannot be set", full)
	}
	twice := exit.Usagef("%q was given more than once, or both whole and in parts", full)
	if o.values[name] != nil {
		return twice
	}
	if t, complete := nested(a); t != nil && (rest != "" || index >= 0) {
		switch {
		case t.NestingMode == tfjson.SchemaNestingModeMap:
			return exit.Usagef("%q: give the whole map as one HCL value, such as --set '%s={key = {...}}'", full, name)
		case rest == "":
			return exit.Usagef("%q is an object: set one of its fields", full)
		}
		c := o.child(name, max(index, 0), func() *object { return newNested(t) })
		c.complete = complete
		return c.set(full, rest, s)
	}
	if index >= 0 {
		return exit.Usagef("%q: give the whole list as one value, such as --set '%s=%s'", full, name, example(a.AttributeType))
	}
	if rest != "" {
		if !a.AttributeType.IsMapType() {
			return exit.Usagef("%q does not exist: %s is a single value of type %s", full, name, TypeOf(a))
		}
		tokens, nulls, err := value(full, a.AttributeType.ElementType(), a.Sensitive, s)
		if err != nil {
			return err
		}
		if o.keys[name] == nil {
			o.keys[name] = map[string]hclwrite.Tokens{}
		}
		if o.keys[name][rest] != nil {
			return twice
		}
		o.keys[name][rest] = tokens
		o.addNulls(name+"."+rest, nulls)
		return nil
	}
	if o.keys[name] != nil || o.children[name] != nil {
		return twice
	}
	typ := a.AttributeType
	if a.AttributeNestedType != nil {
		typ = cty.DynamicPseudoType
	}
	tokens, nulls, err := value(full, typ, a.Sensitive, s)
	if err != nil {
		return err
	}
	o.values[name] = tokens
	o.addNulls(name, nulls)
	return nil
}

func (o *object) addNulls(prefix string, names []string) {
	for _, n := range names {
		o.nulls = append(o.nulls, prefix+"."+n)
	}
}

// nullNames lists the attributes filled with null, without the index of repeated items.
func (o *object) nullNames(prefix string) []string {
	var out []string
	for _, n := range o.nulls {
		out = append(out, prefix+n)
	}
	if o.complete {
		for n := range o.attrs {
			if !o.given(n) {
				out = append(out, prefix+n)
			}
		}
	}
	for n, list := range o.children {
		for _, c := range list {
			out = append(out, c.nullNames(prefix+n+".")...)
		}
	}
	return out
}

func (o *object) given(name string) bool {
	return o.values[name] != nil || o.keys[name] != nil || o.children[name] != nil
}

// value returns the HCL of a setting and the names of the attributes filled with null.
func value(path string, typ cty.Type, sensitive bool, s Setting) (hclwrite.Tokens, []string, error) {
	if !utf8.ValidString(s.Value) {
		return nil, nil, exit.Usagef("the value of %q is not valid UTF-8 text", path)
	}
	if s.Expr {
		tokens, err := expression(path, s.Value)
		return tokens, nil, err
	}
	if sensitive {
		return nil, nil, exit.Usagef("%q is sensitive. Keep the value out of the code: declare a variable and use --expr %s=var.NAME", path, path)
	}
	raw := cty.StringVal(s.Value)
	if typ != cty.String && !typ.IsPrimitiveType() {
		v, ok := literal(s.Value)
		switch {
		case ok:
			raw = v
		case typ != cty.DynamicPseudoType:
			return nil, nil, exit.Usagef("%q needs a value of type %s, such as %s", path, typeexpr.TypeString(typ), example(typ))
		}
	}
	raw, nulls, err := completeObjects(path, raw, typ)
	if err != nil {
		return nil, nil, err
	}
	v, err := convert.Convert(raw, typ)
	if err != nil {
		return nil, nil, exit.Usagef("%q needs a value of type %s: %v", path, typeexpr.TypeString(typ), err)
	}
	return hclwrite.TokensForValue(v), nulls, nil
}

// completeObjects gives null to the attributes that the objects in v leave out, and
// returns their names. It refuses attributes that typ does not have, because the
// conversion to typ would drop them without a word.
func completeObjects(path string, v cty.Value, typ cty.Type) (cty.Value, []string, error) {
	if v.IsNull() || !v.CanIterateElements() {
		return v, nil, nil
	}
	keyed := v.Type().IsObjectType() || v.Type().IsMapType()
	if keyed != (typ.IsObjectType() || typ.IsMapType()) || (!typ.IsObjectType() && !typ.IsCollectionType()) {
		return v, nil, nil // the conversion explains the difference
	}
	var nulls []string
	if !keyed {
		var items []cty.Value
		for _, e := range v.AsValueSlice() {
			item, names, err := completeObjects(path, e, typ.ElementType())
			if err != nil {
				return v, nil, err
			}
			items, nulls = append(items, item), append(nulls, names...)
		}
		return cty.TupleVal(items), nulls, nil
	}
	fields := v.AsValueMap()
	if fields == nil {
		fields = map[string]cty.Value{}
	}
	if typ.IsObjectType() {
		known := slices.Sorted(maps.Keys(typ.AttributeTypes()))
		for _, n := range slices.Sorted(maps.Keys(fields)) {
			if !typ.HasAttribute(n) {
				return v, nil, exit.Usagef("%q: there is no attribute %q. Available: %s", path, n, strings.Join(known, ", "))
			}
		}
		if len(fields) == 0 && len(known) > 0 {
			return v, nil, exit.Usagef("%q has an empty object: set at least one of %s", path, strings.Join(known, ", "))
		}
	}
	for _, n := range slices.Sorted(maps.Keys(fields)) {
		t := cty.NilType
		if typ.IsObjectType() {
			t = typ.AttributeType(n)
		} else {
			t = typ.ElementType()
		}
		field, names, err := completeObjects(path+"."+n, fields[n], t)
		if err != nil {
			return v, nil, err
		}
		fields[n] = field
		for _, name := range names {
			nulls = append(nulls, n+"."+name)
		}
	}
	if typ.IsObjectType() {
		for n, t := range typ.AttributeTypes() {
			if _, ok := fields[n]; !ok {
				fields[n] = cty.NullVal(t)
				nulls = append(nulls, n)
			}
		}
	}
	return cty.ObjectVal(fields), nulls, nil
}

// literal evaluates an HCL value without variables or functions.
func literal(s string) (cty.Value, bool) {
	expr, diags := hclsyntax.ParseExpression([]byte(s), "", hcl.InitialPos)
	if diags.HasErrors() || len(expr.Variables()) > 0 {
		return cty.NilVal, false
	}
	v, diags := expr.Value(nil)
	return v, !diags.HasErrors() && v.IsWhollyKnown()
}

// Repeat writes the count or for_each argument of a block, which is always an
// expression. It goes before the other arguments.
func Repeat(body *hclwrite.Body, count, forEach string) error {
	name, flag, s := "count", "--count", count
	if forEach != "" {
		name, flag, s = "for_each", "--for-each", forEach
	}
	if s == "" {
		return nil
	}
	if count != "" && forEach != "" {
		return exit.Usagef("use --count or --for-each, not both")
	}
	tokens, err := expression(flag, s)
	if err != nil {
		return err
	}
	if expr, _ := hclsyntax.ParseExpression([]byte(s), "", hcl.InitialPos); forEach != "" {
		if _, list := expr.(*hclsyntax.TupleConsExpr); list {
			return exit.Usagef("--for-each needs a map or a set, not a list: use toset(%s)", s)
		}
	}
	body.SetAttributeRaw(name, tokens)
	body.AppendNewline()
	return nil
}

func expression(path, s string) (hclwrite.Tokens, error) {
	// ParseExpression refuses anything after the expression, so the text cannot add
	// other arguments or blocks.
	if _, diags := hclsyntax.ParseExpression([]byte(s), "", hcl.InitialPos); diags.HasErrors() {
		return nil, exit.Usagef("%q: %q is not a valid expression: %s", path, s, diags[0].Summary)
	}
	f, diags := hclwrite.ParseConfig([]byte("x = "+s+"\n"), "", hcl.InitialPos)
	if diags.HasErrors() || f.Body().GetAttribute("x") == nil {
		return nil, exit.Usagef("%q: write the expression %q in one line", path, s)
	}
	return f.Body().GetAttribute("x").Expr().BuildTokens(nil), nil
}

// example is a value that a field of type t accepts. Objects show two attributes, as
// the others are filled with null.
func example(t cty.Type) string {
	switch {
	case t == cty.Number:
		return "1"
	case t == cty.Bool:
		return "true"
	case t.IsMapType():
		return "{key = " + example(t.ElementType()) + "}"
	case t.IsObjectType():
		var fields []string
		for _, n := range slices.Sorted(maps.Keys(t.AttributeTypes())) {
			if len(fields) < 2 {
				fields = append(fields, n+" = "+example(t.AttributeType(n)))
			}
		}
		return "{" + strings.Join(fields, ", ") + "}"
	case t.IsCollectionType() && t.ElementType() == cty.Number:
		return "[1, 2]"
	case t.IsCollectionType() && t.ElementType() != cty.String:
		return "[" + example(t.ElementType()) + "]"
	case t.IsCollectionType():
		return `["a", "b"]`
	}
	return `"value"`
}

func (o *object) names() []string {
	var out []string
	for n, a := range o.attrs {
		if a.Required || a.Optional {
			out = append(out, n)
		}
	}
	for n := range o.blocks {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func (o *object) missing(prefix string) []string {
	var out []string
	for _, n := range slices.Sorted(maps.Keys(o.attrs)) {
		if o.attrs[n].Required && o.values[n] == nil && o.keys[n] == nil && o.children[n] == nil {
			t := o.attrs[n].AttributeNestedType
			if t == nil || t.NestingMode != tfjson.SchemaNestingModeSingle {
				out = append(out, prefix+n)
				continue
			}
			// Ask for the fields of the object. Without required ones, {} is enough.
			o.child(n, 0, func() *object { return newNested(t) })
		}
	}
	for n, nb := range o.blocks {
		if nb.MinItems > 0 && nb.NestingMode != tfjson.SchemaNestingModeMap {
			for i := range int(nb.MinItems) {
				o.child(n, i, func() *object { return newObject(nb.Block) })
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(o.children)) {
		for _, i := range slices.Sorted(maps.Keys(o.children[n])) {
			p := prefix + n
			if i > 0 || len(o.children[n]) > 1 {
				p += "[" + strconv.Itoa(i) + "]"
			}
			out = append(out, o.children[n][i].missing(p+".")...)
		}
	}
	return out
}

func (o *object) checkCounts(prefix string) error {
	for n, list := range o.children {
		limit := 0 // no limit
		if nb := o.blocks[n]; nb != nil {
			limit = int(nb.MaxItems)
			if nb.NestingMode == tfjson.SchemaNestingModeSingle || nb.NestingMode == tfjson.SchemaNestingModeGroup {
				limit = 1
			}
		} else if t, _ := nested(o.attrs[n]); t.NestingMode == tfjson.SchemaNestingModeSingle {
			limit = 1
		}
		if limit > 0 && len(list) > limit {
			return exit.Usagef("%s%s accepts at most %d", prefix, n, limit)
		}
		for i := range len(list) {
			if list[i] == nil {
				return exit.Usagef("%s%s[%d] is missing: number repeated items from 0, without gaps", prefix, n, i)
			}
			if err := list[i].checkCounts(prefix + n + "."); err != nil {
				return err
			}
		}
	}
	return nil
}

// attributes returns the values in the order they are written: required first.
func (o *object) attributes() []hclwrite.ObjectAttrTokens {
	given := map[string]hclwrite.Tokens{}
	maps.Copy(given, o.values)
	for n, m := range o.keys {
		var entries []hclwrite.ObjectAttrTokens
		for _, k := range slices.Sorted(maps.Keys(m)) {
			entries = append(entries, hclwrite.ObjectAttrTokens{Name: key(k), Value: m[k]})
		}
		given[n] = hclwrite.TokensForObject(entries)
	}
	for n, list := range o.children {
		if o.blocks[n] != nil {
			continue
		}
		var items []hclwrite.Tokens
		for _, i := range slices.Sorted(maps.Keys(list)) {
			items = append(items, hclwrite.TokensForObject(list[i].attributes()))
		}
		if t, _ := nested(o.attrs[n]); t.NestingMode == tfjson.SchemaNestingModeSingle {
			given[n] = items[0]
		} else {
			given[n] = hclwrite.TokensForTuple(items)
		}
	}
	if o.complete {
		for n, a := range o.attrs {
			if given[n] == nil {
				given[n] = hclwrite.TokensForValue(cty.NullVal(a.AttributeType))
			}
		}
	}
	names := slices.SortedFunc(maps.Keys(given), func(a, b string) int {
		if ra, rb := o.attrs[a].Required, o.attrs[b].Required; ra != rb {
			if ra {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})
	out := make([]hclwrite.ObjectAttrTokens, len(names))
	for i, n := range names {
		out[i] = hclwrite.ObjectAttrTokens{Name: hclwrite.TokensForIdentifier(n), Value: given[n]}
	}
	return out
}

func key(k string) hclwrite.Tokens {
	if hclsyntax.ValidIdentifier(k) && k != "for" {
		return hclwrite.TokensForIdentifier(k)
	}
	return hclwrite.TokensForValue(cty.StringVal(k))
}

func (o *object) write(body *hclwrite.Body) {
	content := false
	for _, a := range o.attributes() {
		body.SetAttributeRaw(string(a.Name[0].Bytes), a.Value)
		content = true
	}
	for _, n := range slices.Sorted(maps.Keys(o.children)) {
		if o.blocks[n] == nil {
			continue
		}
		for _, i := range slices.Sorted(maps.Keys(o.children[n])) {
			if content {
				body.AppendNewline()
			}
			o.children[n][i].write(body.AppendNewBlock(n, nil).Body())
			content = true
		}
	}
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// TypeOf names the type of an attribute as Terraform does.
func TypeOf(a *tfjson.SchemaAttribute) string {
	if a.AttributeNestedType != nil {
		return "nested object (" + string(a.AttributeNestedType.NestingMode) + ")"
	}
	return typeexpr.TypeString(a.AttributeType)
}

// Attribute finds the attribute at path, or nil.
func Attribute(b *tfjson.SchemaBlock, path string) *tfjson.SchemaAttribute {
	o := newObject(b)
	for {
		name, _, rest, err := step(path)
		if err != nil {
			return nil
		}
		if a := o.attrs[name]; a != nil {
			if rest == "" || a.AttributeNestedType == nil {
				return a
			}
			o, path = newNested(a.AttributeNestedType), rest
			continue
		}
		nb := o.blocks[name]
		if nb == nil || rest == "" {
			return nil
		}
		o, path = newObject(nb.Block), rest
	}
}

// Optional lists the paths of optional fields that are not deprecated, going down at
// most depth levels of blocks and nested objects.
func Optional(b *tfjson.SchemaBlock, depth int) []string {
	out := newObject(b).optional("", depth)
	slices.SortStableFunc(out, func(a, b string) int {
		return cmp.Compare(strings.Count(a, "."), strings.Count(b, "."))
	})
	return out
}

func (o *object) optional(prefix string, depth int) []string {
	var out []string
	for _, n := range slices.Sorted(maps.Keys(o.attrs)) {
		a := o.attrs[n]
		if a.Deprecated || (!a.Optional && !a.Required) {
			continue
		}
		if t := a.AttributeNestedType; t != nil && t.NestingMode != tfjson.SchemaNestingModeMap {
			if depth > 0 {
				out = append(out, newNested(t).optional(prefix+n+".", depth-1)...)
			}
			continue
		}
		if a.Optional || prefix != "" {
			out = append(out, prefix+n)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(o.blocks)) {
		nb := o.blocks[n]
		if depth > 0 && nb.NestingMode != tfjson.SchemaNestingModeMap && (nb.Block == nil || !nb.Block.Deprecated) {
			out = append(out, newObject(nb.Block).optional(prefix+n+".", depth-1)...)
		}
	}
	return out
}
