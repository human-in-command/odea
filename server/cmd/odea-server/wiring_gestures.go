package main

import "odea/server/internal/ports"

type gestureService interface {
	SetGestureObserver(observer ports.GestureObserver)
}

func observeGestures(observer ports.GestureObserver, services ...gestureService) {
	for _, service := range services {
		service.SetGestureObserver(observer)
	}
}
