package main

import (
	"context"
	"time"
)

// 这两个小辅助让用例不必各自重复时间/上下文来源（也方便将来换成可注入的时钟）。
func timeForTest() time.Time { return time.Now() }

func contextForTest() context.Context { return context.Background() }
