package tools

import "sync"

type Counters struct {
	mu    sync.Mutex
	state CountersState
}

func (c *Counters) addCall(withJQ bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.NumCalls++
	if withJQ {
		c.state.NumCallsWithJQ++
	}
}

type CountersState struct {
	NumCalls       int `json:"num_calls"`
	NumCallsWithJQ int `json:"num_calls_with_jq"`
}

func (c *Counters) GetAndReset() CountersState {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.state
	c.state = CountersState{}
	return state
}
