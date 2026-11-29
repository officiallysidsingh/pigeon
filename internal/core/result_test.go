package core_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestResultOutcome(t *testing.T) {
	tests := []struct {
		name string
		r    core.Result
		want core.Outcome
	}{
		{"ok", core.Result{REST: &core.RESTResult{Status: 200}}, core.OutcomeOK},
		{"redirect is ok", core.Result{REST: &core.RESTResult{Status: 302}}, core.OutcomeOK},
		{"client error", core.Result{REST: &core.RESTResult{Status: 400}}, core.OutcomeErrorStatus},
		{"server error", core.Result{REST: &core.RESTResult{Status: 503}}, core.OutcomeErrorStatus},
		{"grpc ok", core.Result{GRPC: &core.GRPCResult{Code: "OK"}}, core.OutcomeOK},
		{"grpc error status", core.Result{GRPC: &core.GRPCResult{Code: "NOT_FOUND", CodeNumber: 5}}, core.OutcomeErrorStatus},
		{"grpc err wins", core.Result{Err: "boom", GRPC: &core.GRPCResult{Code: "OK"}}, core.OutcomeTransport},
		{"transport", core.Result{Err: "boom"}, core.OutcomeTransport},
		{"err wins over status", core.Result{Err: "boom", REST: &core.RESTResult{Status: 200}}, core.OutcomeTransport},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.r.Outcome())
		})
	}
}

func TestInvalidBodyErrorText(t *testing.T) {
	err := &core.InvalidBodyError{Line: 2, Column: 3, Msg: "bad"}
	require.Equal(t, "invalid JSON body at line 2, column 3: bad", err.Error())
}
