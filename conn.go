package tdx

import (
	"context"
	"fmt"
	"net"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/injoyai/base/maps/wait"
	"github.com/injoyai/conv"
	"github.com/injoyai/ios/v2"
	"github.com/injoyai/ios/v2/client"
	"github.com/injoyai/tdx/v2/protocol"
)

// WithRedial 断线重连
func WithRedial(b ...bool) client.Option {
	return client.WithRedial(b...)
}

// DefaultDialTimeout bounds initial connection attempts, including retries and setup.
const DefaultDialTimeout = 30 * time.Second

// ios 按注册顺序同步分发事件。回调内的 Close 不能等待读取循环或首次拨号返回。
func trackCallbacks(c *client.Client, active *atomic.Int32, options []client.Option) {
	if len(options) == 0 {
		return
	}
	mark := func(delta int32) {
		c.OnConnected(func(*client.Client) { active.Add(delta) })
		c.OnDisconnect(func(*client.Client, error) { active.Add(delta) })
		c.OnDealMessage(func(*client.Client, ios.Acker) { active.Add(delta) })
	}
	mark(1)
	c.SetOption(options...)
	mark(-1)
}

func dialWithContexts(lifecycle, initial context.Context, callbacks *atomic.Int32, dial ios.DialFunc, timeout time.Duration, setup, heartbeat func() *protocol.Frame, decode func(*protocol.Response, any) (any, error), op ...client.Option) (*conn, error) {
	ctx, cancel := context.WithCancel(lifecycle)
	connectCtx, stopConnect := context.WithTimeout(initial, DefaultDialTimeout)
	stopLifecycle := context.AfterFunc(ctx, stopConnect)
	defer stopConnect()
	defer stopLifecycle()
	// 门面在首次握手前还没有可查询的连接，须从拨号开始共用回调计数。
	if callbacks == nil {
		callbacks = new(atomic.Int32)
	}
	cli := &conn{
		callbacks:   callbacks,
		wait:        wait.New(timeout),
		waitTimeout: timeout,
		decode:      decode,
		pending:     make(map[string]pendingRequest),
		cancelRun:   cancel,
		closing:     ctx.Done(),
		writeGate:   make(chan struct{}, 1),
	}

	c := client.New(cli.cancelableDial(dial))
	cli.native = c
	c.Logger = newConnectionLogger(nil)
	c.OnDealMessage(cli.handleMessage)
	c.OnDisconnect(func(c *client.Client, err error) {
		// ios 拨号失败会复用 Closer，Reset 不清理上一条连接的关闭函数。
		c.Closer.SetCloseFunc(nil)
		cli.waitMu.Lock()
		cli.writer.err = err
		cli.waitMu.Unlock()
		// 此时当次 done 已关闭，后续写入会被拒绝。先等已开始的写入更新完统计。
		// 握手失败时由持有门控的连接回调同步触发断开，不能再次取得门控。
		if !cli.initializing.Load() {
			cli.writeGate <- struct{}{}
			<-cli.writeGate
		}
	})

	// ios v2 同步执行连接回调，但不返回回调错误。首次握手沿用建连期限，
	// 启动 Run 前切换到连接生命周期，此后的失败只关闭当次传输。
	handshakeCtx := connectCtx
	c.OnConnected(func(c *client.Client) {
		// 原生选项 SetDial 可替换 SDK 拨号函数。旧连接已在断开时排空写入，
		// 仍须在发布新连接前持有门控，直到最后一个连接回调返回。
		if !cli.initializing.Swap(true) {
			cli.writeGate <- struct{}{}
		}
		w := cli.wrapWriter(c)
		cli.waitMu.Lock()
		timeout := cli.waitTimeout
		cli.waitMu.Unlock()
		handshake, stop := context.WithTimeout(handshakeCtx, timeout)
		defer stop()
		if _, err := w.writeLocked(handshake, setup().Bytes()); err != nil {
			_ = c.CloseWithErr(err)
			return
		}
		cli.goHeartbeat(w, heartbeat().Bytes())
	})
	trackCallbacks(c, callbacks, op)
	// ios 按注册顺序执行连接回调。回调可能读取写入统计，全部返回后才能放行业务帧和心跳。
	c.OnConnected(func(*client.Client) {
		cli.initializing.Store(false)
		<-cli.writeGate
	})
	err := c.Dial(connectCtx)
	if err == nil {
		// 传输关闭失败会跳过断开回调。Run 尚未启动，收到关闭信号后
		// 可直接读取当次握手的原始错误，不会与重连重置 Closer 竞争。
		select {
		case <-c.Closer.Done():
			err = c.Closer.Err()
		default:
		}
	}
	if err != nil {
		// 两个父上下文可能同时结束；生命周期回调不能把请求的截止错误降为普通取消。
		if initial.Err() != nil {
			err = initial.Err()
		} else if lifecycle.Err() != nil {
			err = lifecycle.Err()
		} else if connectCtx.Err() != nil {
			err = connectCtx.Err()
		}
		cancel()
		return nil, err
	}

	handshakeCtx = ctx
	go c.Run(ctx)

	return cli, nil
}

// pendingRequest 与等待者在 waitMu 下同时登记，解码前先核对命令。
type pendingRequest struct {
	command uint16
	cache   any
}

// conn 只负责传输、请求关联及连接生命周期，业务编解码由具体协议连接提供。
type conn struct {
	decode       func(*protocol.Response, any) (any, error)
	native       *client.Client // 私有客户端，禁止从具体连接替换协议回调或传输。
	output       ios.MoreWriter // 稳定写入口，重连只替换内部连接快照。
	wait         *wait.Entity   //内部响应关联；请求超时通过 SetTimeout 配置
	pending      map[string]pendingRequest
	msgID        uint32 //消息id,使用SendFrame自动累加
	waitMu       sync.Mutex
	waitTimeout  time.Duration
	writer       *frameWriter
	writeGate    chan struct{}
	initializing atomic.Bool
	callbacks    *atomic.Int32
	cancelRun    context.CancelFunc
	closing      <-chan struct{}
}

// Close 取消整个连接生命周期，关闭后不再重连。同步回调执行期间通过 Done 等待退出。
func (cn *conn) Close() error {
	return cn.close(cn.callbacks == nil || cn.callbacks.Load() == 0)
}

func (cn *conn) close(wait bool) error {
	if cn.cancelRun != nil {
		cn.cancelRun()
		w := cn.currentWriter()
		if w != nil && w.conn != nil {
			_ = w.conn.Close() // 解除读取阻塞，由读取协程结束当次连接。
		}
		if !wait {
			return nil
		}
		<-cn.native.Done()
	}
	return cn.native.Close()
}

// Done 在客户端运行循环结束时关闭。自动重连期间保持打开。
func (cn *conn) Done() <-chan struct{} { return cn.native.Done() }

// Closed 报告当前连接是否已断开，不表示是否允许自动重连。
func (cn *conn) Closed() bool { return cn.Err() != nil }

// Err 返回当前连接的关闭原因。
func (cn *conn) Err() error {
	cn.waitMu.Lock()
	defer cn.waitMu.Unlock()
	w := cn.writer
	select {
	case <-w.done:
		if w.err != nil {
			return w.err
		}
		return net.ErrClosed // 底层关闭信号先于断开回调，传输关闭失败时也可能跳过回调。
	default:
		return nil
	}
}

// GetKey 返回当前连接地址标识。
func (cn *conn) GetKey() string { return cn.currentWriter().server }

// handleMessage 处理服务器响应的数据
func (cn *conn) handleMessage(c *client.Client, msg ios.Acker) {

	defer func() {
		if e := recover(); e != nil {
			cn.logger().Error("处理响应时发生异常", "panic", e, "stack", string(debug.Stack()))
		}
	}()

	payload := msg.Bytes()
	f, err := protocol.Decode(payload)
	if err != nil {
		cn.logger().Error("解析响应帧失败", "err", err)
		if len(payload) >= 16 {
			key := conv.String(protocol.Uint32(payload[5:9]))
			cn.waitMu.Lock()
			cn.wait.Done(key, nil, err)
			delete(cn.pending, key)
			cn.waitMu.Unlock()
		}
		return
	}
	key := conv.String(f.MsgID)
	cn.waitMu.Lock()
	req, ok := cn.pending[key]
	delete(cn.pending, key)
	cn.waitMu.Unlock()
	if !ok {
		return // 握手、心跳及已清理的迟到响应没有等待者。
	}
	// 解码和应用日志回调可能查询连接状态，不能持有 waitMu。
	var resp any
	if f.Type != req.command {
		err = fmt.Errorf("消息 %d 响应命令不匹配，期望 %#04x，收到 %#04x", f.MsgID, req.command, f.Type)
	} else if resp, err = cn.decode(f, req.cache); err != nil {
		cn.logger().Error("解码行情响应失败", "msg_id", f.MsgID, "err", err)
		resp = nil
	}
	cn.waitMu.Lock()
	defer cn.waitMu.Unlock()
	cn.wait.Done(key, resp, err)
}

// SetTimeout 设置超时时间
func (cn *conn) SetTimeout(t time.Duration) {
	cn.waitMu.Lock()
	defer cn.waitMu.Unlock()
	cn.waitTimeout = t
	cn.wait.SetTimeout(t)
}

// SendFrame 发送数据,并等待响应
func (cn *conn) SendFrame(f *protocol.Frame, cache ...any) (any, error) {
	return cn.SendFrameContext(context.Background(), f, cache...)
}

// SendFrameContext cancels this request. Aborting a partially written frame closes
// that transport; cancellation while waiting for a response keeps it reusable.
func (cn *conn) SendFrameContext(parent context.Context, f *protocol.Frame, cache ...any) (any, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	f.MsgID = atomic.AddUint32(&cn.msgID, 1)
	if f.MsgID == 0 { // 零号保留给握手和心跳。
		f.MsgID = atomic.AddUint32(&cn.msgID, 1)
	}
	key := conv.String(f.MsgID)
	req := pendingRequest{command: f.Type}
	if len(cache) > 0 {
		req.cache = cache[0]
	}
	type result struct {
		value any
		err   error
	}
	done := make(chan result, 1)
	// 先注册完整回调再发送；注册和响应处理互斥，避免依赖内部的 list 竞争。
	cn.waitMu.Lock()
	timeout := cn.waitTimeout
	w := cn.writer
	cn.pending[key] = req
	cn.wait.Async(key, func(value any, err error) { done <- result{value, err} }, 1, 0)
	cn.waitMu.Unlock()
	defer func() {
		cn.waitMu.Lock()
		defer cn.waitMu.Unlock()
		cn.wait.Done(key, nil)
		delete(cn.pending, key)
	}()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	timeoutError := func() error {
		if err := parent.Err(); err != nil {
			return err
		}
		return requestTimeout{}
	}
	data := f.Bytes()
	written := make(chan error, 1)
	go func() {
		_, err := w.write(ctx, data)
		written <- err
	}()
	select {
	case err := <-written:
		if err != nil {
			if ctx.Err() != nil {
				return nil, timeoutError()
			}
			return nil, err
		}
	case <-ctx.Done():
		return nil, timeoutError()
	}
	select {
	case r := <-done:
		return r.value, r.err
	case <-cn.closing:
	case <-w.done:
	case <-ctx.Done():
		return nil, timeoutError()
	}
	// 收到响应后紧接着断线时，优先交付当前请求已经解码的结果。
	select {
	case r := <-done:
		return r.value, r.err
	default:
		return nil, net.ErrClosed
	}
}

type requestTimeout struct{}

func (requestTimeout) Error() string { return "超时" }
func (requestTimeout) Unwrap() error { return context.DeadlineExceeded }
func (requestTimeout) Timeout() bool { return true }
