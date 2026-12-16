package market

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"sync"
)

// AssignmentStore 保存单个市场的证券归属。Load 可用 nil 表示空表。
// Save 接收独立快照，成功时替换全部记录。取消查询只结束等待，已开始的保存会继续。
// 同一市场的存储操作串行执行，不能在回调中再次更新该市场。
type AssignmentStore interface {
	Load(prefix string) (map[string]Exchange, error)
	Save(prefix string, codes map[string]Exchange) error
}

type assignmentMarket interface {
	configureStore(AssignmentStore) error
	importAssignments([]Instrument) error
}

func (step assignmentMiddleware) register(id ID) error {
	ex, ok := id.Exchange()
	if !ok {
		return fmt.Errorf("未定义的行情市场 %s", id)
	}
	route, _ := routeFor(ex)
	// 同一市场下的指数等路由不参与数字代码归属判定。
	m, ok := route.resolver().(assignmentMarket)
	if !route.Snapshot || !ok {
		return fmt.Errorf("市场 %s 不支持证券归属中间件", route.ID)
	}
	return step(m)
}

// 每个需要消除代码歧义的市场持有一张归属表。writeGate 串行化变更，
// mu 保护内存读写，网络查询和文件读写均不占用 mu。
type assignmentTable struct {
	writeGate chan struct{}
	mu        sync.RWMutex
	store     AssignmentStore
	prefix    string
	dirty     bool // 旧文件待合并保存，或上次探测结果尚未写入成功。
	codes     map[string]Exchange
	pending   map[string]*assignmentProbe
}

func (t *assignmentTable) lockWrite(ctx context.Context) bool {
	t.mu.Lock()
	if t.writeGate == nil {
		t.writeGate = make(chan struct{}, 1)
	}
	t.mu.Unlock()
	select {
	case t.writeGate <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (t *assignmentTable) unlockWrite() { <-t.writeGate }

type assignmentProbe struct {
	ready    chan struct{}
	exchange Exchange
	err      error
}

func (t *assignmentTable) knownExchange(code string) (Exchange, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	ex, ok := t.codes[code]
	return ex, ok
}

func (t *assignmentTable) resolve(ctx context.Context, code string, query func() (Exchange, error)) (ex Exchange, err error) {
	for {
		t.mu.Lock()
		if known, ok := t.codes[code]; ok {
			t.mu.Unlock()
			return known, nil
		}
		p := t.pending[code]
		if p == nil {
			break
		}
		t.mu.Unlock()
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-p.ready:
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			// 发起探测的连接取消时，其他连接仍可独立完成查询。
			if errors.Is(p.err, context.Canceled) || errors.Is(p.err, context.DeadlineExceeded) {
				continue
			}
			return p.exchange, p.err
		}
	}
	if t.pending == nil {
		t.pending = make(map[string]*assignmentProbe)
	}
	p := &assignmentProbe{ready: make(chan struct{})}
	t.pending[code] = p
	t.mu.Unlock()

	// 探测不持锁。回调异常退出时也应唤醒等待者。
	p.err = errors.New("证券归属探测已中断")
	defer func() {
		t.finishProbe(ctx, code, p)
		ex, err = p.exchange, p.err
		if ctxErr := ctx.Err(); ctxErr != nil {
			ex, err = 0, ctxErr
		}
	}()
	p.exchange, p.err = query()
	return p.exchange, p.err
}

func (t *assignmentTable) finishProbe(ctx context.Context, code string, p *assignmentProbe) {
	locked := t.lockWrite(ctx)
	t.mu.Lock()
	known, exists := t.codes[code]
	if exists {
		p.exchange, p.err = known, nil
	} else if err := ctx.Err(); err != nil {
		p.exchange, p.err = 0, err
	}
	// 加载目录时会更换 pending，之前发出的请求不能写入新表。
	current := t.pending[code] == p
	if current {
		delete(t.pending, code)
	}
	save := locked && current && !exists && p.err == nil
	if save {
		if t.codes == nil {
			t.codes = make(map[string]Exchange)
		}
		t.codes[code] = p.exchange
	}
	close(p.ready)
	t.mu.Unlock()
	if !locked {
		return
	}
	if !save || t.store == nil {
		t.unlockWrite()
		return
	}
	if ctx.Done() == nil {
		t.saveProbe()
		return
	}
	// Save 不可取消。持有写入权后才启动任务，取消只结束等待，
	// 同一市场的后续保存、导入和存储切换必须等当前快照写完。
	done := make(chan struct{})
	go func() {
		defer close(done)
		t.saveProbe()
	}()
	select {
	case <-ctx.Done():
	case <-done:
	}
}

func (t *assignmentTable) saveProbe() {
	defer t.unlockWrite()
	var err error
	defer func() {
		// 保存可能已脱离调用方，外部存储的 panic 按本次写入失败处理。
		if r := recover(); r != nil {
			err = fmt.Errorf("证券归属存储异常: %v", r)
		}
		t.dirty = err != nil
		if err != nil {
			slog.Warn("证券探测归属保存失败，当前进程继续使用内存缓存", "error", err)
		}
	}()
	err = t.store.Save(t.prefix, maps.Clone(t.codes))
}

// 批量导入可修正已有归属。配置存储时，成功保存后再发布新表。
func (t *assignmentTable) merge(changes map[string]Exchange) error {
	if len(changes) == 0 {
		return nil
	}
	t.lockWrite(context.Background())
	defer t.unlockWrite()
	changed := t.dirty
	for code, ex := range changes {
		if old, ok := t.codes[code]; !ok || old != ex {
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}
	codes := make(map[string]Exchange, len(t.codes)+len(changes))
	maps.Copy(codes, t.codes)
	maps.Copy(codes, changes)
	if t.store != nil {
		if err := t.store.Save(t.prefix, maps.Clone(codes)); err != nil {
			return err
		}
	}
	t.mu.Lock()
	t.codes = codes
	t.dirty = false
	t.mu.Unlock()
	return nil
}

// 先加载和校验，成功后才替换存储与内存表。旧请求不能写入新存储。
func (t *assignmentTable) useStore(store AssignmentStore, prefix string, valid func(string, Exchange) bool, legacy ...string) error {
	t.lockWrite(context.Background())
	defer t.unlockWrite()
	var codes map[string]Exchange
	var migrate bool
	if store != nil {
		if v := reflect.ValueOf(store); v.Kind() == reflect.Pointer && v.IsNil() {
			return errors.New("证券归属存储为空指针")
		}
		load := func(key string) (map[string]Exchange, error) {
			items, err := store.Load(key)
			if err != nil {
				return nil, fmt.Errorf("加载 %s 证券归属: %w", key, err)
			}
			for code, ex := range items {
				if !valid(code, ex) {
					return nil, fmt.Errorf("%s: 无效的证券归属 %s / %d", key, code, ex)
				}
			}
			return items, nil
		}
		items, err := load(prefix)
		if err != nil {
			return err
		}
		codes = maps.Clone(items)
		if _, files := store.(fileStore); files && items == nil {
			codes = make(map[string]Exchange)
			for _, old := range legacy {
				items, err := load(old)
				if err != nil {
					return err
				}
				maps.Copy(codes, items)
			}
			migrate = len(codes) > 0
		}
	}
	t.mu.Lock()
	t.prefix, t.store, t.codes = prefix, store, codes
	t.dirty = migrate
	t.pending = nil
	t.mu.Unlock()
	return nil
}
