package rpc

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// wellKnown holds the JSON zero form of the well-known types whose JSON
// encoding is not an object of their fields.
var wellKnown = map[protoreflect.FullName]string{
	"google.protobuf.Timestamp":   `"1970-01-01T00:00:00Z"`,
	"google.protobuf.Duration":    `"0s"`,
	"google.protobuf.Any":         `{}`,
	"google.protobuf.Struct":      `{}`,
	"google.protobuf.Value":       `null`,
	"google.protobuf.ListValue":   `[]`,
	"google.protobuf.FieldMask":   `""`,
	"google.protobuf.StringValue": `""`,
	"google.protobuf.BytesValue":  `""`,
	"google.protobuf.BoolValue":   `false`,
	"google.protobuf.DoubleValue": `0`,
	"google.protobuf.FloatValue":  `0`,
	"google.protobuf.Int32Value":  `0`,
	"google.protobuf.Int64Value":  `0`,
	"google.protobuf.UInt32Value": `0`,
	"google.protobuf.UInt64Value": `0`,
}

// Skeleton returns an example JSON message for md, indented by two spaces,
// with every field present in field-number order under its JSON name:
// scalars at their zero value, enums as their first value's name, repeated
// fields as [], maps as {}, only the first member of each oneof, nested
// messages expanded and well-known types in their JSON zero form. A message
// type already being expanded higher in the same branch is emitted as {}, so
// recursive types terminate.
func Skeleton(md protoreflect.MessageDescriptor) string {
	var out bytes.Buffer
	// The compact form is valid JSON by construction, so Indent cannot fail.
	_ = json.Indent(&out, []byte(skeletonMessage(md, map[protoreflect.FullName]bool{})), "", "  ")
	return out.String()
}

// skeletonMessage returns md as compact JSON; expanding lists the message
// types being expanded on the current branch.
func skeletonMessage(md protoreflect.MessageDescriptor, expanding map[protoreflect.FullName]bool) string {
	if s, ok := wellKnown[md.FullName()]; ok {
		return s
	}
	if expanding[md.FullName()] {
		return "{}"
	}
	expanding[md.FullName()] = true
	defer delete(expanding, md.FullName())

	fields := make([]protoreflect.FieldDescriptor, 0, md.Fields().Len())
	for i := range md.Fields().Len() {
		fields = append(fields, md.Fields().Get(i))
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Number() < fields[j].Number() })

	parts := make([]string, 0, len(fields))
	for _, fd := range fields {
		if od := fd.ContainingOneof(); od != nil && od.Fields().Get(0) != fd {
			continue
		}
		parts = append(parts, strconv.Quote(fd.JSONName())+":"+skeletonField(fd, expanding))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func skeletonField(fd protoreflect.FieldDescriptor, expanding map[protoreflect.FullName]bool) string {
	switch {
	case fd.IsMap():
		return "{}"
	case fd.IsList():
		return "[]"
	}
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return skeletonMessage(fd.Message(), expanding)
	case protoreflect.EnumKind:
		return strconv.Quote(string(fd.Enum().Values().Get(0).Name()))
	case protoreflect.BoolKind:
		return "false"
	case protoreflect.StringKind, protoreflect.BytesKind:
		return `""`
	default:
		return "0"
	}
}
