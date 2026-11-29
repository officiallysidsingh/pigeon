package rpc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"
)

// resolver finds message and extension types in the catalog's files first
// and then in the types linked into this binary, so google.protobuf.* and
// google.rpc.* messages work inside Any fields even when the server does not
// describe them.
type resolver struct{ types *dynamicpb.Types }

func (r resolver) FindMessageByName(name protoreflect.FullName) (protoreflect.MessageType, error) {
	if mt, err := r.types.FindMessageByName(name); err == nil {
		return mt, nil
	}
	return protoregistry.GlobalTypes.FindMessageByName(name)
}

func (r resolver) FindMessageByURL(url string) (protoreflect.MessageType, error) {
	if mt, err := r.types.FindMessageByURL(url); err == nil {
		return mt, nil
	}
	return protoregistry.GlobalTypes.FindMessageByURL(url)
}

func (r resolver) FindExtensionByName(name protoreflect.FullName) (protoreflect.ExtensionType, error) {
	if xt, err := r.types.FindExtensionByName(name); err == nil {
		return xt, nil
	}
	return protoregistry.GlobalTypes.FindExtensionByName(name)
}

func (r resolver) FindExtensionByNumber(message protoreflect.FullName, field protoreflect.FieldNumber) (protoreflect.ExtensionType, error) {
	if xt, err := r.types.FindExtensionByNumber(message, field); err == nil {
		return xt, nil
	}
	return protoregistry.GlobalTypes.FindExtensionByNumber(message, field)
}

// marshalOptions renders a message as indented JSON with every field shown,
// zero values included.
func marshalOptions(r resolver) protojson.MarshalOptions {
	return protojson.MarshalOptions{Multiline: true, Indent: "  ", EmitDefaultValues: true, Resolver: r}
}

// parseMessage reads text as the JSON form of a md message. Empty or blank
// text means {}.
func parseMessage(md protoreflect.MessageDescriptor, text string, r resolver) (proto.Message, error) {
	if strings.TrimSpace(text) == "" {
		text = "{}"
	}
	msg := dynamicpb.NewMessage(md)
	if err := (protojson.UnmarshalOptions{Resolver: r}).Unmarshal([]byte(text), msg); err != nil {
		return nil, fmt.Errorf("invalid message: %w", err)
	}
	return msg, nil
}

// renderMessage writes msg as indented JSON.
func renderMessage(msg proto.Message, r resolver) (string, error) {
	b, err := marshalOptions(r).Marshal(msg)
	if err != nil {
		return "", fmt.Errorf("render response: %w", err)
	}
	return tidyJSON(b, "  "), nil
}

// tidyJSON rewrites protojson output with fixed spacing. protojson
// deliberately varies its whitespace between builds; the content is kept. An
// empty indent gives a single line.
func tidyJSON(b []byte, indent string) string {
	var one bytes.Buffer
	_ = json.Compact(&one, b) // protojson only writes valid JSON
	if indent == "" {
		return one.String()
	}
	var out bytes.Buffer
	_ = json.Indent(&out, one.Bytes(), "", indent)
	return out.String()
}
