// Package counter
//
// ----------------develop info----------------
//
//	@Author Jimmy
//	@DateTime 2025-4-14 17:09
//
// --------------------------------------------
package counter

import (
	"encoding/json"
	"github.com/jimmy-boss/go-ticker"
	"github.com/jimmy-boss/go-tool/gwaitgroup"
	"sync/atomic"
	"time"
)

type OptionPro func(*CounterPro)

type CounterPro struct {
	counter
	Total        atomic.Uint64          `json:"-"`
	SubCounters  map[string]*CounterPro `json:"sub,omitempty"`
	secondTicker *gticker.Ticker
	minuteTicker *gticker.Ticker
	hourTicker   *gticker.Ticker
}

func WithSecondTickerDefault() OptionPro {
	return func(c *CounterPro) {
		c.secondTicker = gticker.NewTicker(time.Second, gticker.WithTickFunc(func() { c.Minute.Add(c.ResetSecond()) }))
	}
}

func WithMinuteTickerDefault() OptionPro {
	return func(c *CounterPro) {
		c.minuteTicker = gticker.NewTicker(time.Minute, gticker.WithTickFunc(func() { c.Hour.Add(c.ResetMinute()) }))
	}
}

func WithHourTickerDefault() OptionPro {
	return func(c *CounterPro) {
		c.hourTicker = gticker.NewTicker(time.Hour, gticker.WithTickFunc(func() { c.Total.Add(c.ResetHour()) }))
	}
}

func WithSecondTicker(ticker *gticker.Ticker) OptionPro {
	return func(c *CounterPro) {
		c.secondTicker = ticker
	}
}

func WithMinuteTicker(ticker *gticker.Ticker) OptionPro {
	return func(c *CounterPro) {
		c.minuteTicker = ticker
	}
}

func WithHourTicker(ticker *gticker.Ticker) OptionPro {
	return func(c *CounterPro) {
		c.hourTicker = ticker
	}
}

func NewCounterPro(ops ...OptionPro) *CounterPro {
	pro := &CounterPro{
		SubCounters: make(map[string]*CounterPro),
	}
	for _, op := range ops {
		op(pro)
	}
	return pro
}

// Run 运行主逻辑
func (c *CounterPro) Run() {
	var wg gwaitgroup.WaitGroup

	if c.secondTicker != nil {
		wg.Go(c.secondTicker.Start)
	}

	if c.minuteTicker != nil {
		wg.Go(c.minuteTicker.Start)
	}

	if c.hourTicker != nil {
		wg.Go(c.hourTicker.Start)
	}

	wg.Wait()
}

// --- 子计数器管理（需要锁） ------------------------------------------

// Sub 获取或创建子计数器（类似 Prometheus Labels），但是注意，添加的子计数器是没有任何属性的，如果要增加ticker属性，请使用AddSub方法
func (c *CounterPro) Sub(key string) *CounterPro {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.SubCounters == nil {
		c.SubCounters = make(map[string]*CounterPro)
	}
	if _, ok := c.SubCounters[key]; !ok {
		c.SubCounters[key] = NewCounterPro()
	}
	return c.SubCounters[key]
}

// AddSub 增加子计数器，注意，同名key会被覆盖
func (c *CounterPro) AddSub(key string, sub *CounterPro) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.SubCounters[key]; ok {
		return ErrKeyAlreadyExists
	}
	c.SubCounters[key] = sub

	return nil
}

// LoadTotal 原子读取total
func (c *CounterPro) LoadTotal() uint64 {
	return c.Total.Load()
}

// AddTotal 原子增加total计数
func (c *CounterPro) AddTotal(v uint64) uint64 {
	return c.Total.Add(v)
}

// RemoveSub 删除子计数器
func (c *CounterPro) RemoveSub(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.SubCounters, key)
}

// VisitSubs 遍历所有子计数器（读锁）
func (c *CounterPro) VisitSubs(fn func(key string, sub *CounterPro)) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for k, v := range c.SubCounters {
		fn(k, v)
	}
}

// Stop 停止所有计数器
func (c *CounterPro) Stop() {
	if c.secondTicker != nil {
		c.secondTicker.Stop()
	}
	if c.minuteTicker != nil {
		c.minuteTicker.Stop()
	}
	if c.hourTicker != nil {
		c.hourTicker.Stop()
	}
}

// --- JSON 序列化支持 ------------------------------------------------

// MarshalJSON 实现 json.Marshaler，将 atomic.Uint64 输出为普通 uint64
func (c *CounterPro) MarshalJSON() ([]byte, error) {
	// 构建临时结构体，避免递归调用 MarshalJSON
	type Alias CounterPro
	return json.Marshal(&struct {
		Total  uint64 `json:"total,omitempty"`
		Second uint64 `json:"second,omitempty"`
		Minute uint64 `json:"minute,omitempty"`
		Hour   uint64 `json:"hour,omitempty"`
		*Alias
	}{
		Total:  c.Total.Load(),
		Second: c.LoadSecond(),
		Minute: c.LoadMinute(),
		Hour:   c.LoadHour(),
		Alias:  (*Alias)(c),
	})
}
