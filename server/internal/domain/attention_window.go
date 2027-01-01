package domain

import "time"

func AttentionLooksBackTo(now time.Time) time.Time { return now.Add(-attentionRepeatWindow) }
