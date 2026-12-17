package dataset

import (
	"encoding/json"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"crawler/control-plane/internal/store"
)

// Schema is the supported Draft-07 subset. Optional constraints must distinguish
// zero from an absent limit. Only schema nodes carry presentation metadata.
type Schema struct {
	Type        string             `json:"type"`
	Title       string             `json:"title,omitempty"`
	Description string             `json:"description,omitempty"`
	Properties  map[string]*Schema `json:"properties,omitempty"`
	Order       []string           `json:"x-order,omitempty"`
	Required    []string           `json:"required,omitempty"`
	Additional  *bool              `json:"additionalProperties,omitempty"`
	Items       *Schema            `json:"items,omitempty"`
	Enum        []any              `json:"enum,omitempty"`
	MinLength   *int               `json:"minLength,omitempty"`
	MaxLength   *int               `json:"maxLength,omitempty"`
	MinItems    *int               `json:"minItems,omitempty"`
	MaxItems    *int               `json:"maxItems,omitempty"`
	Minimum     *float64           `json:"minimum,omitempty"`
	Maximum     *float64           `json:"maximum,omitempty"`
}

var keywords = map[string][]string{
	"object":  {"properties", "required", "additionalProperties", "x-order"},
	"array":   {"items", "minItems", "maxItems"},
	"string":  {"enum", "minLength", "maxLength"},
	"integer": {"enum", "minimum", "maximum"},
	"number":  {"enum", "minimum", "maximum"},
	"boolean": {"enum"},
}

// Inspect exact keyword names before decoding: encoding/json otherwise accepts
// case-insensitive matches, null optionals and discards unsupported keywords.
func checkNode(value any, path string, depth int, count *int) error {
	n, ok := value.(map[string]any)
	kind, _ := n["type"].(string)
	allowed, known := keywords[kind]
	invalid := func(msg string) error { return store.Invalid(path + ": " + msg) }
	if !ok || !known || depth == 0 && kind != "object" {
		return invalid("类型无效，根节点须为 object")
	}
	if depth > 10 {
		return invalid("嵌套超过 10 层")
	}
	for k, v := range n {
		if v == nil || k != "type" && k != "title" && k != "description" && !slices.Contains(allowed, k) {
			return invalid("不支持的关键字或空值: " + k)
		}
	}
	switch kind {
	case "object":
		props, _ := n["properties"].(map[string]any)
		if len(props) == 0 || n["additionalProperties"] != false {
			return invalid("须定义非空 properties 和 additionalProperties: false")
		}
		*count += len(props)
		if *count > 4096 {
			return invalid("字段超过 4096 个")
		}
		for name, child := range props {
			if !fieldName.MatchString(name) {
				return invalid("字段名无效: " + name)
			}
			if err := checkNode(child, path+"."+name, depth+1, count); err != nil {
				return err
			}
		}
	case "array":
		return checkNode(n["items"], path+"[]", depth+1, count)
	}
	return nil
}

func ParseSchema(raw json.RawMessage) (*Schema, error) {
	var doc any
	if json.Unmarshal(raw, &doc) != nil {
		return nil, store.Invalid("jsonSchema 无效")
	}
	if err := checkNode(doc, "$", 0, new(int)); err != nil {
		return nil, err
	}
	var s Schema
	if json.Unmarshal(raw, &s) != nil {
		return nil, store.Invalid("jsonSchema 关键字的值类型无效")
	}
	if err := s.normalize("$"); err != nil {
		return nil, err
	}
	return &s, nil
}

func (s *Schema) validNames(names []string) bool {
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] || s.Properties[name] == nil {
			return false
		}
		seen[name] = true
	}
	return true
}

func validRange(min, max *int) bool {
	return (min == nil || *min >= 0 && *min <= 1<<53-1) && (max == nil || *max >= 0 && *max <= 1<<53-1) && (min == nil || max == nil || *min <= *max)
}

func safeNumber(v float64) bool { return math.Abs(v) <= 1<<53-1 }
func (s *Schema) accepts(v any) bool {
	switch x := v.(type) {
	case string:
		return s.Type == "string" && !strings.ContainsRune(x, 0)
	case bool:
		return s.Type == "boolean"
	case float64:
		return safeNumber(x) && (s.Type == "number" || s.Type == "integer" && math.Trunc(x) == x)
	}
	return false
}

func (s *Schema) normalize(path string) error {
	invalid := func(msg string) error { return store.Invalid(path + ": " + msg) }
	s.Title = strings.TrimSpace(s.Title)
	if utf8.RuneCountInString(s.Title) > 100 || strings.ContainsRune(s.Title+s.Description, 0) {
		return invalid("显示名或描述无效")
	}
	if !validRange(s.MinLength, s.MaxLength) || !validRange(s.MinItems, s.MaxItems) ||
		s.Minimum != nil && !safeNumber(*s.Minimum) || s.Maximum != nil && !safeNumber(*s.Maximum) ||
		s.Minimum != nil && s.Maximum != nil && *s.Minimum > *s.Maximum {
		return invalid("范围约束无效")
	}
	if s.Enum != nil {
		if len(s.Enum) == 0 {
			return invalid("enum 不能为空")
		}
		seen := map[any]bool{}
		for _, v := range s.Enum {
			if !s.accepts(v) || seen[v] {
				return invalid("enum 值类型错误或重复")
			}
			seen[v] = true
		}
	}
	if s.Items != nil {
		return s.Items.normalize(path + "[]")
	}
	if s.Properties != nil {
		if s.Order == nil {
			for name := range s.Properties {
				s.Order = append(s.Order, name)
			}
			sort.Strings(s.Order)
		}
		if len(s.Order) != len(s.Properties) || !s.validNames(s.Order) || !s.validNames(s.Required) {
			return invalid("x-order 或 required 含缺失、未知或重复字段")
		}
		sort.Strings(s.Required)
		if len(s.Required) == 0 {
			s.Required = nil
		}
		for _, name := range s.Order {
			if err := s.Properties[name].normalize(path + "." + name); err != nil {
				return err
			}
		}
	}
	return nil
}

// Definition keeps order for the existing reference lock, but never sends it
// to Ajv. Do not filter property names such as title or description.
func (s Schema) Definition(keepOrder bool) Schema {
	s.Title = ""
	if !keepOrder {
		s.Order = nil
	}
	if s.Items != nil {
		item := s.Items.Definition(keepOrder)
		s.Items = &item
	}
	if s.Properties != nil {
		props := make(map[string]*Schema, len(s.Properties))
		for name, child := range s.Properties {
			value := child.Definition(keepOrder)
			props[name] = &value
		}
		s.Properties = props
	}
	return s
}

func (s *Schema) ValidateAcquisition(rules map[string]string) error {
	matched := 0
	var walk func(*Schema, string, bool) error
	walk = func(n *Schema, path string, covered bool) error {
		if note, ok := rules[path]; ok && path != "" {
			if strings.TrimSpace(note) == "" {
				return store.Invalid("获取方式不能为空: " + path)
			}
			matched++
			covered = true
		}
		if n.Items != nil {
			return walk(n.Items, path+"[]", covered)
		}
		if n.Properties == nil && !covered {
			return store.Invalid("缺少字段获取方式: " + path)
		}
		for _, name := range n.Order {
			key := name
			if path != "" {
				key = path + "." + name
			}
			if err := walk(n.Properties[name], key, covered); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(s, "", false); err != nil {
		return err
	}
	if matched != len(rules) {
		return store.Invalid("acquisition 存在未知字段路径")
	}
	return nil
}
