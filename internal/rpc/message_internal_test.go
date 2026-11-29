package rpc

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestParseMessageError(t *testing.T) {
	md := (&descriptorpb.FileDescriptorProto{}).ProtoReflect().Descriptor()
	r := resolver{types: dynamicpb.NewTypes(nil)}
	// protojson varies its spacing between runs, so only the stable end of
	// each Detail is compared.
	for in, want := range map[string]MessageError{
		`{"nope":1}`:          {Line: 1, Column: 2, Detail: `(line 1:2): unknown field "nope"`},
		"{\n  \"name\": bad}": {Line: 2, Column: 11, Detail: "(line 2:11): invalid value bad"},
		`{"name":`:            {Detail: "unexpected EOF"},
	} {
		_, err := parseMessage(md, in, r)
		var me *MessageError
		require.True(t, errors.As(err, &me), "%q: %v", in, err)
		require.Equal(t, want.Line, me.Line, in)
		require.Equal(t, want.Column, me.Column, in)
		require.True(t, strings.HasSuffix(me.Detail, want.Detail), "%q: %q", in, me.Detail)
		require.Equal(t, "invalid message: "+me.Detail, err.Error())
	}
}
