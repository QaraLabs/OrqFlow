package mockserver

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestHTTPExecutorTopicsReturnsServiceTopicsOnly(t *testing.T) {
	executor := NewHTTPExecutor(":17401", func() bool { return true })
	definition := workflow.WorkflowDefinition{
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: "start", Outgoing: []workflow.FlowEdgeSpec{{ID: "start->service-a", From: "start", To: "service-a"}}},
			{ID: "service-a", Kind: "service", Topic: "enrich-request", Outgoing: []workflow.FlowEdgeSpec{{ID: "service-a->receive-a", From: "service-a", To: "receive-a"}}},
			{ID: "receive-a", Kind: "receive", Topic: "approval-received", Outgoing: []workflow.FlowEdgeSpec{{ID: "receive-a->finish", From: "receive-a", To: "finish"}}},
			{ID: "finish", Kind: "finish"},
		},
	}

	got := executor.Topics(definition)
	want := []string{"enrich-request"}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected topics: got %v want %v", got, want)
	}
}

func TestServerAndHTTPExecutorRoundTrip(t *testing.T) {
	addr := freeAddr(t)
	server := New(addr, func() (workflow.WorkflowSnapshot, error) {
		return workflow.WorkflowSnapshot{Definition: workflow.WorkflowDefinition{Blocks: []workflow.BlockSpec{
			{ID: "price", Kind: workflow.BlockKindService, Topic: "price-order"},
			{ID: "approval", Kind: workflow.BlockKindReceive, Topic: "approve-order"},
		}}}, nil
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
	})
	if err := server.Start(); err != nil {
		t.Fatalf("second start should be idempotent: %v", err)
	}

	executor := NewHTTPExecutor(addr, func() bool { return true })
	mutations, err := executor.Execute(context.Background(), workflow.WorkflowSnapshot{}, workflow.Request{RequestID: "req-1", Context: map[string]any{"ok": true}}, workflow.ExecutionState{ExecutionID: "exec-1"}, workflow.BlockSpec{ID: "price", Topic: "price-order"})
	if err != nil {
		t.Fatal(err)
	}
	if mutations["service.lastTopic"] != "price-order" || mutations["service.lastHandledAt"] != "req-1" {
		t.Fatalf("unexpected mutations: %+v", mutations)
	}

	resp, err := http.Get("http://127.0.0.1" + addr + "/topics/approve-order")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("receive topic should not be accepted by mock service, got %s", resp.Status)
	}
}

func TestHTTPExecutorDisabledAndControllerStatus(t *testing.T) {
	executor := NewHTTPExecutor(":1", func() bool { return false })
	_, err := executor.Execute(context.Background(), workflow.WorkflowSnapshot{}, workflow.Request{}, workflow.ExecutionState{}, workflow.BlockSpec{Topic: "price-order"})
	if err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("expected disabled error, got %v", err)
	}

	controller := NewController(nil, false)
	if controller.Enabled() {
		t.Fatal("controller should start disabled")
	}
	if err := controller.Start(); err != nil {
		t.Fatal(err)
	}
	if !controller.Status().Enabled {
		t.Fatalf("expected enabled status")
	}
	if err := controller.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if controller.Status().Enabled {
		t.Fatalf("expected disabled status after stop")
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()[len("127.0.0.1"):]
}
