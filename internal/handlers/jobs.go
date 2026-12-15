package handlers

import (
	"context"
	"sync"
)

// Jobs runs background work on the server's shutdown context and adds it to
// the WaitGroup the server waits on before it closes the database.
type Jobs struct {
	ctx context.Context
	wg  *sync.WaitGroup
}

// NewJobs returns Jobs that run on ctx and are tracked by wg.
func NewJobs(ctx context.Context, wg *sync.WaitGroup) *Jobs {
	return &Jobs{ctx: ctx, wg: wg}
}

// Go runs f in a goroutine with the shutdown context.
func (j *Jobs) Go(f func(ctx context.Context)) {
	j.wg.Go(func() { f(j.ctx) })
}
