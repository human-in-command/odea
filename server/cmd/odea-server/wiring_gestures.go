package main

import appshared "odea/server/internal/app/shared"

type gestureService interface {
	SetGestureObserver(rule appshared.GestureRule)
}

func observeGestures(rule appshared.GestureRule, services ...gestureService) {
	for _, service := range services {
		service.SetGestureObserver(rule)
	}
}
