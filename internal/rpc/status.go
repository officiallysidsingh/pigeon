package rpc

import (
	"encoding/base64"
	"fmt"
	"sort"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/code"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/anypb"

	// Make the standard google.rpc error detail types decodable.
	_ "google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// codeName is the canonical name of a status code, as in google.rpc.Code.
func codeName(c codes.Code) string {
	if name, ok := code.Code_name[int32(c)]; ok {
		return name
	}
	return fmt.Sprintf("CODE_%d", uint32(c))
}

// metadataPairs lists md as enabled pairs, one per value, sorted by key and
// then in the order received. Values of binary keys (ending in -bin) are
// base64 encoded.
func metadataPairs(md metadata.MD) []core.Pair {
	keys := make([]string, 0, len(md))
	for k := range md {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []core.Pair
	for _, k := range keys {
		for _, v := range md[k] {
			if strings.HasSuffix(k, "-bin") {
				v = base64.StdEncoding.EncodeToString([]byte(v))
			}
			out = append(out, core.Pair{Name: k, Value: v, Enabled: true})
		}
	}
	return out
}

// renderDetail writes one status detail as single-line JSON with its
// "@type", or names its type URL when it cannot be decoded.
func renderDetail(a *anypb.Any, r resolver) string {
	b, err := protojson.MarshalOptions{EmitDefaultValues: true, Resolver: r}.Marshal(a)
	if err != nil {
		return a.GetTypeUrl() + " (cannot decode)"
	}
	return tidyJSON(b, "")
}
