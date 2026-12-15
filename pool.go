package tdx

import (
	"context"
	"errors"
	"reflect"
	"sync"

	"github.com/injoyai/base/safe"
)

// ClientPool 借出的客户端类型与连接池工厂的返回类型相同。
type ClientPool[T CommonClient] interface {
	// DoContext 支持取消借用等待，负责将 ctx 绑定到回调使用的请求视图。
	// 回调不得保留或关闭视图，也不得修改共享超时。
	DoContext(context.Context, func(T) error) error
}

// NewPool 调用 dial 创建固定数量的客户端，由池负责关闭。
func NewPool[T CommonClient](dial func() (T, error), number int) (*Pool[T], error) {
	if number <= 0 {
		number = 1
	}
	ch := make(chan T, number)
	p := &Pool[T]{ch: ch, Closer: safe.NewCloser()}
	p.SetCloseFunc(func(error) error {
		p.mu.Lock()
		close(ch)
		p.mu.Unlock()
		var err error
		for c := range ch {
			err = errors.Join(err, c.Close())
		}
		return err
	})
	for i := 0; i < number; i++ {
		c, err := dial()
		if err != nil {
			_ = p.Close()
			return nil, err
		}
		// 工厂可能返回 nil 接口，也可能返回包装了空指针的接口。
		v := reflect.ValueOf(c)
		if !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil()) {
			_ = p.Close()
			return nil, errors.New("连接工厂返回空客户端")
		}
		p.ch <- c
	}
	return p, nil
}

type Pool[T CommonClient] struct {
	ch chan T
	mu sync.Mutex // 归还与关闭 channel 互斥；借用中的连接归还后再关闭。
	*safe.Closer
}

func (p *Pool[T]) Get() (T, error) {
	return p.GetContext(context.Background())
}

// GetContext 只在等待借用时使用 ctx，调用者须用 Put 归还原客户端。
func (p *Pool[T]) GetContext(ctx context.Context) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-p.Done():
		return zero, p.Err()
	case c, ok := <-p.ch:
		if !ok {
			return zero, p.Err()
		}
		if err := ctx.Err(); err != nil {
			p.Put(c)
			return zero, err
		}
		select {
		case <-p.Done():
			_ = c.Close()
			return zero, p.Err()
		default:
			return c, nil
		}
	}
}

func (p *Pool[T]) Put(c T) {
	p.mu.Lock()
	// 已关闭时不能进入发送分支，即使 select 同时发现两个就绪分支。
	select {
	case <-p.Done():
		p.mu.Unlock()
		_ = c.Close()
		return
	default:
	}
	select {
	case <-p.Done():
		p.mu.Unlock()
		_ = c.Close()
	case p.ch <- c:
		p.mu.Unlock()
	}
}

func (p *Pool[T]) Do(fn func(T) error) error {
	return p.DoContext(context.Background(), fn)
}

// DoContext 把请求视图交给 fn，结束后归还原客户端。回调不得关闭、保留视图或修改共享超时。
func (p *Pool[T]) DoContext(ctx context.Context, fn func(T) error) error {
	c, err := p.GetContext(ctx)
	if err != nil {
		return err
	}
	defer p.Put(c)
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(WithContext(ctx, c))
}

func (p *Pool[T]) Go(fn func(T)) error {
	c, err := p.Get()
	if err != nil {
		return err
	}
	go func(c T) {
		defer p.Put(c)
		fn(c)
	}(c)
	return nil
}
