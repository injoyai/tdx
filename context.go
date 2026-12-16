package tdx

import (
	"context"

	"github.com/injoyai/tdx/v2/protocol"
)

// WithContext 返回类型仍为 T 的请求视图。取消时停止等待和后续分页，
// 中断写入可能留下半帧，此时会关闭当次传输。
// 视图共享连接和重连生命周期，关闭视图会关闭原客户端，池内借用方不得关闭。
// 自定义客户端可实现 WithContext(context.Context) T，返回类型须与传入的静态类型一致。
// 未实现时返回原对象，由客户端自己的单次请求超时控制。
func WithContext[T CommonClient](ctx context.Context, c T) T {
	if ctx == nil {
		panic("tdx: nil context")
	}
	// 接口持有原生连接时，方法返回具体指针而非接口 T。视图的动态类型与原对象相同。
	switch v := any(c).(type) {
	case *MarketClient:
		return any(v.WithContext(ctx)).(T)
	case *StConn:
		return any(v.WithContext(ctx)).(T)
	case *ExConn:
		return any(v.WithContext(ctx)).(T)
	case interface{ WithContext(context.Context) T }:
		return v.WithContext(ctx)
	default:
		return c
	}
}

func requestContext(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func (c *MarketClient) WithContext(ctx context.Context) *MarketClient {
	if ctx == nil {
		panic("tdx: nil context")
	}
	v := &MarketClient{marketState: c.marketState, requestCtx: ctx}
	v.queries = &queries{client: v}
	return v
}
func (c *MarketClient) requestContext() context.Context { return requestContext(c.requestCtx) }

func (c *StConn) WithContext(ctx context.Context) *StConn {
	if ctx == nil {
		panic("tdx: nil context")
	}
	v := &StConn{conn: c.conn, quoteState: c.quoteState, requestCtx: ctx}
	v.queries = &queries{source: v}
	return v
}
func (c *StConn) requestContext() context.Context { return requestContext(c.requestCtx) }
func (c *StConn) SendFrame(f *protocol.Frame, cache ...any) (any, error) {
	return c.conn.SendFrameContext(c.requestContext(), f, cache...)
}

func (c *ExConn) WithContext(ctx context.Context) *ExConn {
	if ctx == nil {
		panic("tdx: nil context")
	}
	v := &ExConn{conn: c.conn, requestCtx: ctx}
	v.queries = &queries{source: v}
	return v
}
func (c *ExConn) requestContext() context.Context { return requestContext(c.requestCtx) }
func (c *ExConn) SendFrame(f *protocol.Frame, cache ...any) (any, error) {
	return c.conn.SendFrameContext(c.requestContext(), f, cache...)
}

func (q *queries) context() context.Context {
	if q.client != nil {
		return q.client.requestContext()
	}
	if source, ok := q.source.(interface{ requestContext() context.Context }); ok {
		return source.requestContext()
	}
	return context.Background()
}
