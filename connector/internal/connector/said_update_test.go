package connector

import "testing"

func TestSayServedVersionOncePerVersion(t *testing.T) {
	c := &Connector{updateWake: make(chan struct{}, 1)}
	c.SayServedVersion("")
	select {
	case <-c.UpdateWakeup():
		t.Fatal("vide : rien à dire")
	default:
	}
	c.SayServedVersion("0.1.92")
	select {
	case <-c.UpdateWakeup():
	default:
		t.Fatal("une version dite : réveil attendu")
	}
	c.SayServedVersion("0.1.92")
	select {
	case <-c.UpdateWakeup():
		t.Fatal("déjà dite : un seul réveil par version")
	default:
	}
	c.SayServedVersion("0.1.93")
	select {
	case <-c.UpdateWakeup():
	default:
		t.Fatal("une nouvelle version : réveil attendu")
	}
}
