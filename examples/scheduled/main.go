package main

import (
	"context"
	"fmt"
	"time"

	"github.com/qlchub/hive/v2"
)

type watch struct{ root string }
type branches struct{}
type complete struct{ prefix string }

type reader struct {
	active  *watch
	refresh hive.Slot
	paths   hive.Slot
	changes func(context.Context, string) (string, error)
	lookup  func(context.Context, string) ([]string, error)
}

func (a *reader) HandleMessage(ctx *hive.Context, msg hive.Message) error {
	switch req := msg.(type) {
	case *hive.Request[*watch, string]:
		var delay time.Duration
		if a.active == req.Payload {
			delay = 2 * time.Second
		}
		if req.Context().Err() == nil {
			a.active = req.Payload
		}
		root := req.Payload.root
		req.Schedule(ctx, func(ctx context.Context) (string, error) {
			return a.changes(ctx, root)
		}, hive.After(delay), hive.ReplacePending(&a.refresh))
	case *hive.Request[branches, []string]:
		req.Response() <- hive.DataResponse[[]string]{Data: []string{"main"}}
	case *hive.Request[complete, []string]:
		lookup, prefix := a.lookup, req.Payload.prefix
		req.Schedule(ctx, func(ctx context.Context) ([]string, error) {
			return lookup(ctx, prefix)
		}, hive.After(120*time.Millisecond), hive.Latest(&a.paths))
	}
	return nil
}

func main() {
	ctx := context.Background()
	reg := hive.NewRegistry(ctx)
	defer reg.GracefulStop()

	id, err := reg.MustRegisterActorAndRun("reader", func() *reader {
		return &reader{
			changes: func(_ context.Context, root string) (string, error) {
				return "changes in " + root, nil
			},
			lookup: func(_ context.Context, prefix string) ([]string, error) {
				return []string{prefix + "/main.go"}, nil
			},
		}
	})
	if err != nil {
		panic(err)
	}
	target := &watch{root: "src"}
	fmt.Println(reg.Ask[string](ctx, id, target))
	fmt.Println(reg.Ask[[]string](ctx, id, branches{}))
	fmt.Println(reg.Ask[[]string](ctx, id, complete{prefix: "src"}))
}
